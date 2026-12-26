//go:build !fleetlab

package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
)

type execRunner struct{}

func (execRunner) Run(ctx context.Context, bin string, args ...string) ([]byte, error) {
	if strings.HasPrefix(bin, "gateway://") {
		decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(bin, "gateway://"))
		var config []string
		if err != nil || json.Unmarshal(decoded, &config) != nil || len(config) != 2 {
			return nil, fmt.Errorf("invalid gateway configuration")
		}
		return runGateway(ctx, config[0], config[1], args)
	}
	out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("%s %s: %w: %s", bin, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

type gatewayRequest struct {
	Command  string `json:"command"`
	Master   int    `json:"master"`
	Position int    `json:"position,omitempty"`
	Type     string `json:"type,omitempty"`
	Index    string `json:"index,omitempty"`
	Subindex string `json:"subindex,omitempty"`
}
type gatewayResponse struct {
	Output string `json:"output"`
	Error  string `json:"error,omitempty"`
}

func runGateway(ctx context.Context, endpoint, token string, args []string) ([]byte, error) {
	var req gatewayRequest
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-m":
			i++
			if i >= len(args) {
				return nil, fmt.Errorf("missing master")
			}
			req.Master, _ = strconv.Atoi(args[i])
		case "slaves":
			req.Command = "slaves"
		case "upload":
			req.Command = "upload"
		case "--position":
			i++
			if i >= len(args) {
				return nil, fmt.Errorf("missing position")
			}
			req.Position, _ = strconv.Atoi(args[i])
		case "--type":
			i++
			if i >= len(args) {
				return nil, fmt.Errorf("missing type")
			}
			req.Type = args[i]
		default:
			if req.Command == "upload" {
				if req.Index == "" {
					req.Index = args[i]
				} else {
					req.Subindex = args[i]
				}
			} else {
				return nil, fmt.Errorf("unsupported gateway command argument")
			}
		}
	}
	if req.Command != "slaves" && (req.Command != "upload" || req.Index == "" || req.Subindex == "" || !validSDOType(req.Type)) {
		return nil, fmt.Errorf("unsupported read request")
	}
	b, _ := json.Marshal(req)
	r, e := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(endpoint, "/")+"/v1/ethercat/read", strings.NewReader(string(b)))
	if e != nil {
		return nil, e
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	resp, e := client.Do(r)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	var out gatewayResponse
	if e = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); e != nil {
		return nil, e
	}
	if resp.StatusCode/100 != 2 || out.Error != "" {
		return nil, fmt.Errorf("gateway rejected read request: %s", out.Error)
	}
	return []byte(out.Output), nil
}

var runCommand commandRunner = execRunner{}
