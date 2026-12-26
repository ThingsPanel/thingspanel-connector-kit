// Package ifmreplay replays offline ifm IoT Core getdatamulti response points.
// It is a protocol test server, not a physical IO-Link master emulator.
package ifmreplay

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

type Point struct {
	Code int             `json:"code"`
	Data json.RawMessage `json:"data,omitempty"`
}
type Snapshot struct {
	Code int              `json:"code"`
	Data map[string]Point `json:"data"`
}

func Load(r io.Reader) (Snapshot, error) {
	var s Snapshot
	raw, err := io.ReadAll(io.LimitReader(r, (1<<20)+1))
	if err != nil {
		return s, err
	}
	if len(raw) > 1<<20 {
		return s, errors.New("fixture exceeds 1 MiB")
	}
	if err = json.Unmarshal(raw, &s); err != nil {
		return s, err
	}
	if s.Code != 200 || len(s.Data) == 0 {
		return s, errors.New("fixture requires code 200 and nonempty data")
	}
	return s, nil
}

func Handler(snapshot Snapshot, username, password string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "POST required", 405)
			return
		}
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "application/json required", 415)
			return
		}
		var req struct {
			Code string `json:"code"`
			CID  *int   `json:"cid"`
			ADR  string `json:"adr"`
			Data struct {
				Paths []string `json:"datatosend"`
			} `json:"data"`
			Auth struct {
				User     string `json:"user"`
				Password string `json:"passwd"`
			} `json:"auth"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		if err := dec.Decode(&req); err != nil {
			http.Error(w, "invalid JSON", 400)
			return
		}
		var trailing any
		if dec.Decode(&trailing) != io.EOF {
			http.Error(w, "trailing JSON", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		diagnostic := func(code int) { _ = json.NewEncoder(w).Encode(map[string]any{"cid": req.CID, "code": code}) }
		if req.CID == nil || req.Code != "request" || strings.TrimPrefix(req.ADR, "/") != "getdatamulti" || len(req.Data.Paths) == 0 {
			diagnostic(400)
			return
		}
		if username != "" && (req.Auth.User != base64.StdEncoding.EncodeToString([]byte(username)) || req.Auth.Password != base64.StdEncoding.EncodeToString([]byte(password))) {
			diagnostic(403)
			return
		}
		data := map[string]Point{}
		for _, path := range req.Data.Paths {
			key := strings.TrimPrefix(path, "/")
			point, ok := snapshot.Data[key]
			if !ok {
				point, ok = snapshot.Data["/"+key]
			}
			if !ok {
				point = Point{Code: 404}
			}
			data[key] = point
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"cid": req.CID, "code": snapshot.Code, "data": data})
	})
}
