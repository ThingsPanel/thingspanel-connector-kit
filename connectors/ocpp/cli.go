package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
)

func runBridge(args []string) error {
	f := flag.NewFlagSet("bridge", flag.ContinueOnError)
	listen := f.String("listen", "127.0.0.1:9220", "OCPP WebSocket + authenticated snapshot bind address")
	credentials := f.String("stations", "", "station credentials JSON file")
	tokenEnv := f.String("token-env", "OCPP_SNAPSHOT_TOKEN", "environment variable containing snapshot bearer token")
	interval := f.Int("heartbeat", 60, "BootNotification heartbeat interval in seconds")
	cert := f.String("tls-cert", "", "TLS certificate PEM file (pair with tls-key)")
	key := f.String("tls-key", "", "TLS private key PEM file")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 || *credentials == "" {
		return fmt.Errorf("usage: ocpp bridge -stations stations.json [-listen 127.0.0.1:9220]")
	}
	if (*cert == "") != (*key == "") {
		return fmt.Errorf("tls-cert and tls-key must be supplied together")
	}
	b, err := os.ReadFile(*credentials)
	if err != nil {
		return fmt.Errorf("cannot read station credentials: %w", err)
	}
	creds := map[string]stationCredential{}
	if err = json.Unmarshal(b, &creds); err != nil {
		return fmt.Errorf("invalid station credentials JSON")
	}
	bridge, err := newBridge(os.Getenv(*tokenEnv), creds, *interval)
	if err != nil {
		return err
	}
	defer bridge.Close()
	srv := &http.Server{Addr: *listen, Handler: bridge, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 * 1024, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		bridge.Close()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	slog.Info("OCPP monitoring bridge starting", "listen", *listen, "protocols", []string{"ocpp1.6", "ocpp2.0.1", "ocpp2.1"})
	if *cert != "" {
		err = srv.ListenAndServeTLS(*cert, *key)
	} else {
		err = srv.ListenAndServe()
	}
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

// runReplay uses the very same wire frames as the automated integration tests.
func runReplay(args []string) error {
	f := flag.NewFlagSet("replay", flag.ContinueOnError)
	endpoint := f.String("url", "ws://127.0.0.1:9220/ocpp/CP16", "complete station WebSocket URL")
	protocol := f.String("protocol", "ocpp1.6", "negotiated OCPP subprotocol")
	file := f.String("file", "testdata/ocpp16.jsonl", "JSONL CALL frames")
	passwordEnv := f.String("password-env", "OCPP_STATION_PASSWORD", "environment variable containing station Basic password")
	hold := f.Duration("hold", 0, "keep session open this long after replay (less than heartbeat*3)")
	if err := f.Parse(args); err != nil {
		return err
	}
	u, err := url.Parse(*endpoint)
	if err != nil || u.Host == "" || (u.Scheme != "ws" && u.Scheme != "wss") || u.User != nil {
		return fmt.Errorf("invalid station WebSocket URL")
	}
	id := strings.TrimPrefix(u.Path, "/ocpp/")
	if !stationIDPattern.MatchString(id) || versionDirectory(*protocol) == "" || os.Getenv(*passwordEnv) == "" {
		return fmt.Errorf("station path, protocol, and password environment variable are required")
	}
	d := websocket.Dialer{Subprotocols: []string{*protocol}, HandshakeTimeout: 5 * time.Second}
	h := http.Header{"Authorization": []string{"Basic " + base64.StdEncoding.EncodeToString([]byte(id+":"+os.Getenv(*passwordEnv)))}}
	c, resp, err := d.Dial(*endpoint, h)
	if err != nil {
		if resp != nil {
			return fmt.Errorf("WebSocket handshake rejected: HTTP %d", resp.StatusCode)
		}
		return fmt.Errorf("WebSocket dial failed")
	}
	defer c.Close()
	if c.Subprotocol() != *protocol {
		return fmt.Errorf("OCPP subprotocol was not negotiated")
	}
	input, err := os.Open(*file)
	if err != nil {
		return err
	}
	defer input.Close()
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for scanner.Scan() {
		raw := strings.TrimSpace(scanner.Text())
		if raw == "" {
			continue
		}
		call, err := parseCall([]byte(raw))
		if err != nil {
			return err
		}
		_ = c.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if err = c.WriteMessage(websocket.TextMessage, []byte(raw)); err != nil {
			return err
		}
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, reply, err := c.ReadMessage()
		if err != nil {
			return err
		}
		fmt.Println(strings.TrimSpace(string(reply)))
		var frame []any
		if json.Unmarshal(reply, &frame) != nil || len(frame) != 3 || frame[0] != float64(3) || frame[1] != call.ID {
			return fmt.Errorf("CALL %s did not receive matching CALLRESULT", call.Action)
		}
	}
	if err = scanner.Err(); err != nil {
		return err
	}
	if *hold > 0 {
		timer := time.NewTimer(*hold)
		defer timer.Stop()
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
		}
	}
	return c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "replay complete"), time.Now().Add(time.Second))
}
