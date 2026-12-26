package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestLivePythonSimulatorDiscoverCollect(t *testing.T) {
	// Start the exact Python program that the shared Docker runner will use.
	// Only the ephemeral local port differs from live/case.json.
	cmd := exec.Command("python3", "-B", "live/sim.py", "--host", "127.0.0.1", "--port", "0")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err = cmd.Start(); err != nil {
		t.Fatalf("Python3 is required for the live simulator test: %v", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	ready := make(chan string, 1)
	go func() {
		s := bufio.NewScanner(stdout)
		if s.Scan() {
			ready <- s.Text()
		} else {
			ready <- ""
		}
	}()
	var addr string
	select {
	case line := <-ready:
		if !strings.HasPrefix(line, "READY ") {
			t.Fatalf("bad simulator startup: %s", line)
		}
		addr = strings.TrimPrefix(line, "READY ")
	case <-time.After(3 * time.Second):
		t.Fatal("simulator did not start within 3 seconds")
	}
	raw, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	if err = json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	if c.Config["source_id"] != "lab-gb32960" || c.Config["tcp_address"] != "sim-gb32960:32960" {
		t.Fatal("wrong shared-network configuration")
	}
	c.Config["tcp_address"] = addr
	for i := 0; i < 3; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		start := time.Now()
		ds, err := Discover(ctx, c.Config)
		elapsed := time.Since(start)
		cancel()
		if err != nil || len(ds) != 1 || ds[0].ID != c.RemoteID {
			t.Fatalf("discovery %d: %+v %v", i, ds, err)
		}
		if elapsed >= 4*time.Second {
			t.Fatalf("discovery too slow: %v", elapsed)
		}
		readings, err := Collect(context.Background(), c.Config)
		if err != nil {
			t.Fatal(err)
		}
		m := readings[c.RemoteID]
		if m == nil {
			t.Fatal("Collect ID differs from Discover")
		}
		for k, want := range c.Expected {
			b, err := json.Marshal(m[k])
			if err != nil {
				t.Fatal(err)
			}
			var got any
			if err = json.Unmarshal(b, &got); err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Fatalf("poll %d %s: got %v want %v", i, k, got, want)
			}
		}
		t.Logf("discovery %d completed in %s; case expected fields match", i, elapsed.Round(time.Millisecond))
	}
}

func TestMirrorRejectsBadFramesAndStaleSamples(t *testing.T) {
	for _, kind := range []string{"bad_bcc", "2025", "encrypted", "truncated", "stale"} {
		t.Run(kind, func(t *testing.T) {
			l, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			report := currentReport(t, time.Now(), 2)
			switch kind {
			case "bad_bcc":
				report[len(report)-1] ^= 1
			case "2025":
				report[0] = 36
				report[1] = 36
			case "encrypted":
				report[21] = 3
				fixBCC(report)
			case "truncated":
				report = report[:len(report)-2]
			case "stale":
				report = currentReport(t, time.Now().Add(-time.Hour), 2)
			}
			done := make(chan struct{})
			go func() {
				defer close(done)
				c, e := l.Accept()
				if e == nil {
					defer c.Close()
					_, _ = c.Write(report)
				}
			}()
			m, err := Collect(context.Background(), map[string]any{"tcp_address": l.Addr().String()})
			if err == nil || len(m) != 0 {
				t.Fatalf("%s accepted: %v %v", kind, m, err)
			}
			<-done
		})
	}
}

func TestMirrorCancellationAndExclusiveConfig(t *testing.T) {
	if _, err := Collect(context.Background(), map[string]any{"tcp_address": "127.0.0.1:1", "spool_dir": t.TempDir()}); err == nil {
		t.Fatal("ambiguous transport accepted")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		c, e := l.Accept()
		if e == nil {
			defer c.Close()
			var b [1]byte
			_, _ = c.Read(b[:])
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = Collect(ctx, map[string]any{"tcp_address": l.Addr().String()})
	if err == nil || time.Since(start) > time.Second {
		t.Fatal(fmt.Sprintf("cancel did not bound read: %v", err))
	}
	<-done
}
