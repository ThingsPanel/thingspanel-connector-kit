package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type remoteFOCAS struct {
	endpoint, token string
	timeout         time.Duration
}

func parseRemoteFOCAS(cfg map[string]any) (*remoteFOCAS, error) {
	endpoint := value(cfg, "bridge_url")
	if endpoint == "" {
		return nil, nil
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return nil, fmt.Errorf("invalid bridge_url")
	}
	allow, _ := cfg["bridge_allow_http"].(bool)
	if u.Scheme != "https" && !(u.Scheme == "http" && allow) {
		return nil, fmt.Errorf("bridge requires HTTPS or explicit bridge_allow_http")
	}
	token := value(cfg, "bridge_token")
	if strings.ContainsAny(token, "\r\n") {
		return nil, fmt.Errorf("invalid bridge_token")
	}
	seconds, err := integerConfig(cfg, "bridge_timeout_seconds", 3, 1, 14)
	if err != nil {
		return nil, err
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/v1/read"
	u.RawPath = ""
	return &remoteFOCAS{u.String(), token, time.Duration(seconds) * time.Second}, nil
}
func (r *remoteFOCAS) read(ctx context.Context, path int, operation string) ([]byte, error) {
	call, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	body, _ := json.Marshal(map[string]any{"operation": operation, "path": path})
	req, err := http.NewRequestWithContext(call, http.MethodPost, r.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("invalid bridge request")
	}
	req.Header.Set("Content-Type", "application/json")
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return fmt.Errorf("bridge redirects disabled") }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("remote FOCAS bridge unavailable (%s)", safeRemoteError(call.Err()))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("remote FOCAS bridge HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 65537))
	if err != nil {
		return nil, fmt.Errorf("remote bridge read failed")
	}
	if len(b) > 65536 {
		return nil, fmt.Errorf("remote bridge output exceeds limit")
	}
	return b, nil
}
func safeRemoteError(err error) string {
	if err != nil {
		return err.Error()
	}
	return "transport failure"
}
