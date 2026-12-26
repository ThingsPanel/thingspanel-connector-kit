package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type commandRunner interface {
	Run(context.Context, string, ...string) ([]byte, error)
}

type slave struct {
	position int
	alias    int
	relative int
	state    string
	name     string
}

var slaveLine = regexp.MustCompile(`^\s*(\d+)\s+(\d+):(\d+)\s+(\S+)\s+[+E-]\s+(.+?)\s*$`)

func Schema() map[string]any {
	return map[string]any{
		"type":     "object",
		"title":    "IgH EtherCAT 接入点",
		"required": []string{"source_id"},
		"properties": map[string]any{
			"source_id":     map[string]any{"type": "string", "title": "接入点唯一编号"},
			"gateway_url":   map[string]any{"type": "string", "title": "远端只读桥接地址"},
			"gateway_token": map[string]any{"type": "string", "title": "桥接鉴权令牌"},

			"master_index": map[string]any{"type": "integer", "title": "主站编号", "default": 0, "minimum": 0},
			"timeout_ms":   map[string]any{"type": "integer", "title": "单次命令超时毫秒", "default": 5000, "minimum": 100, "maximum": 60000},
			"objects": map[string]any{
				"type": "array", "title": "只读 CoE SDO 采集项",
				"items": map[string]any{"type": "object", "required": []string{"name", "index", "subindex", "type"}, "properties": map[string]any{
					"name":     map[string]any{"type": "string", "title": "遥测名称"},
					"index":    map[string]any{"type": "string", "title": "SDO 索引，十进制或 0x 十六进制"},
					"subindex": map[string]any{"type": "string", "title": "SDO 子索引，十进制或 0x 十六进制"},
					"type":     map[string]any{"type": "string", "enum": []string{"bool", "int8", "int16", "int32", "int64", "uint8", "uint16", "uint32", "uint64", "float", "double", "string"}},
					"scale":    map[string]any{"type": "number", "title": "数值换算系数", "default": 1},
				}},
			},
		},
	}
}

// IDs use IgH's absolute ring position. They repeat while bus topology is unchanged.
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	bin, master, timeout, err := connectionConfig(cfg)
	if err != nil {
		return nil, err
	}
	call, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := runCommand.Run(call, bin, "-m", strconv.Itoa(master), "slaves")
	if err != nil {
		return nil, fmt.Errorf("discover EtherCAT slaves: %w", err)
	}
	slaves, err := parseSlaves(out)
	if err != nil {
		return nil, err
	}
	devices := make([]Device, 0, len(slaves))
	for _, s := range slaves {
		id := fmt.Sprintf("position-%d", s.position)
		devices = append(devices, Device{ID: id, Name: s.name, Description: fmt.Sprintf("IgH master %d, ring position %d, alias %d:%d, state %s", master, s.position, s.alias, s.relative, s.state)})
	}
	return devices, nil
}

// Collect scans once, then uploads only configured CoE SDO entries.
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	bin, master, timeout, err := connectionConfig(cfg)
	if err != nil {
		return nil, err
	}
	objects, err := configuredObjects(cfg)
	if err != nil {
		return nil, err
	}
	call, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := runCommand.Run(call, bin, "-m", strconv.Itoa(master), "slaves")
	if err != nil {
		return nil, fmt.Errorf("scan EtherCAT slaves: %w", err)
	}
	slaves, err := parseSlaves(out)
	if err != nil {
		return nil, err
	}
	readings := make(map[string]map[string]any, len(slaves))
	for _, s := range slaves {
		id := fmt.Sprintf("position-%d", s.position)
		readings[id] = map[string]any{"slave_name": s.name, "ring_position": s.position, "alias": s.alias, "relative_position": s.relative, "state": s.state}
		for _, object := range objects {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			objCtx, objCancel := context.WithTimeout(ctx, timeout)
			args := []string{"-m", strconv.Itoa(master), "upload", "--position", strconv.Itoa(s.position), "--type", object.Type, object.IndexText, object.SubText}
			out, runErr := runCommand.Run(objCtx, bin, args...)
			objCancel()
			if runErr != nil {
				return nil, fmt.Errorf("read %s from slave %s: %w", object.Name, id, runErr)
			}
			v, parseErr := parseSDOValue(string(out), object.Type)
			if parseErr != nil {
				return nil, fmt.Errorf("parse %s from slave %s: %w", object.Name, id, parseErr)
			}
			switch n := v.(type) {
			case float64:
				v = n * object.Scale
			case int64:
				v = float64(n) * object.Scale
			case uint64:
				v = float64(n) * object.Scale
			}
			readings[id][object.Name] = v
		}
	}
	return readings, nil
}

type sdoObject struct {
	Name, IndexText, SubText, Type string
	Scale                          float64
}

func connectionConfig(cfg map[string]any) (string, int, time.Duration, error) {
	bin := strings.TrimSpace(stringValue(cfg["gateway_url"]))
	if bin != "" {
		u, err := url.Parse(bin)
		if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
			return "", 0, 0, errors.New("gateway_url requires an http(s) URL without credentials, query or fragment")
		}
		token := stringValue(cfg["gateway_token"])
		if token == "" {
			return "", 0, 0, errors.New("gateway_token is required with gateway_url")
		}
		encoded, _ := json.Marshal([]string{bin, token})
		bin = "gateway://" + base64.RawURLEncoding.EncodeToString(encoded)
	} else {
		bin = getenv("TP_ETHERCAT_BIN")
	}
	if bin == "" {
		bin = "ethercat"
	}
	master := 0
	if raw, ok := cfg["master_index"]; ok {
		n, err := integer(raw)
		if err != nil || n < 0 || n > 255 {
			return "", 0, 0, errors.New("master_index must be an integer from 0 to 255")
		}
		master = int(n)
	}
	ms := int64(5000)
	if raw, ok := cfg["timeout_ms"]; ok {
		n, err := integer(raw)
		if err != nil || n < 100 || n > 60000 {
			return "", 0, 0, errors.New("timeout_ms must be an integer from 100 to 60000")
		}
		ms = n
	}
	return bin, master, time.Duration(ms) * time.Millisecond, nil
}

func configuredObjects(cfg map[string]any) ([]sdoObject, error) {
	raw, ok := cfg["objects"]
	if !ok || raw == nil {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, errors.New("objects must be an array")
	}
	objects := make([]sdoObject, 0, len(items))
	seen := map[string]bool{}
	for i, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("objects[%d] must be an object", i)
		}
		o := sdoObject{Name: strings.TrimSpace(stringValue(m["name"])), IndexText: strings.TrimSpace(stringValue(m["index"])), SubText: strings.TrimSpace(stringValue(m["subindex"])), Type: strings.ToLower(strings.TrimSpace(stringValue(m["type"]))), Scale: 1}
		if o.Name == "" || o.IndexText == "" || o.SubText == "" || !validSDOType(o.Type) {
			return nil, fmt.Errorf("objects[%d] requires name, index, subindex, and a supported type", i)
		}
		idx, err1 := strconv.ParseUint(o.IndexText, 0, 16)
		sub, err2 := strconv.ParseUint(o.SubText, 0, 8)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("objects[%d] index/subindex out of range or invalid", i)
		}
		o.IndexText, o.SubText = fmt.Sprintf("0x%04x", idx), fmt.Sprintf("0x%02x", sub)
		if rawScale, ok := m["scale"]; ok {
			var err error
			o.Scale, err = numeric(rawScale)
			if err != nil || math.IsNaN(o.Scale) || math.IsInf(o.Scale, 0) {
				return nil, fmt.Errorf("objects[%d].scale must be finite number", i)
			}
		}
		if seen[o.Name] {
			return nil, fmt.Errorf("duplicate telemetry name %q", o.Name)
		}
		seen[o.Name] = true
		objects = append(objects, o)
	}
	return objects, nil
}

func parseSlaves(out []byte) ([]slave, error) {
	var slaves []slave
	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		m := slaveLine.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("unrecognized ethercat slaves output line %q", strings.TrimSpace(line))
		}
		position, _ := strconv.Atoi(m[1])
		alias, _ := strconv.Atoi(m[2])
		relative, _ := strconv.Atoi(m[3])
		slaves = append(slaves, slave{position: position, alias: alias, relative: relative, state: m[4], name: strings.TrimSpace(m[5])})
	}
	for i := 1; i < len(slaves); i++ {
		if slaves[i-1].position >= slaves[i].position {
			return nil, errors.New("ethercat slaves output positions are not strictly increasing")
		}
	}
	return slaves, nil
}

func parseSDOValue(output, typ string) (any, error) {
	fields := strings.Fields(strings.TrimSpace(output))
	if len(fields) == 0 {
		return nil, errors.New("empty SDO response")
	}
	raw := strings.Trim(fields[len(fields)-1], `"`)
	switch typ {
	case "string":
		return strings.Trim(strings.TrimSpace(output), `"`), nil
	case "bool":
		if raw == "1" || strings.EqualFold(raw, "true") {
			return true, nil
		}
		if raw == "0" || strings.EqualFold(raw, "false") {
			return false, nil
		}
		return nil, fmt.Errorf("invalid bool %q", raw)
	case "float", "double":
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("invalid %s %q", typ, raw)
		}
		return v, nil
	}
	if strings.HasPrefix(typ, "int") {
		bits, _ := strconv.Atoi(strings.TrimPrefix(typ, "int"))
		v, err := strconv.ParseInt(raw, 0, bits)
		if err != nil {
			v, err = strconv.ParseInt(raw, 10, bits)
		}
		if err != nil {
			return nil, fmt.Errorf("invalid %s %q", typ, raw)
		}
		return int64(v), nil
	}
	if strings.HasPrefix(typ, "uint") {
		bits, _ := strconv.Atoi(strings.TrimPrefix(typ, "uint"))
		v, err := strconv.ParseUint(raw, 0, bits)
		if err != nil {
			v, err = strconv.ParseUint(raw, 10, bits)
		}
		if err != nil {
			return nil, fmt.Errorf("invalid %s %q", typ, raw)
		}
		return uint64(v), nil
	}
	return nil, fmt.Errorf("unsupported SDO type %q", typ)
}

func validSDOType(typ string) bool {
	switch typ {
	case "bool", "int8", "int16", "int32", "int64", "uint8", "uint16", "uint32", "uint64", "float", "double", "string":
		return true
	default:
		return false
	}
}

func stringValue(v any) string { s, _ := v.(string); return s }

func integer(v any) (int64, error) {
	switch n := v.(type) {
	case int:
		return int64(n), nil
	case int64:
		return n, nil
	case float64:
		if n != math.Trunc(n) {
			return 0, errors.New("not an integer")
		}
		return int64(n), nil
	case json.Number:
		return n.Int64()
	default:
		return 0, errors.New("not an integer")
	}
}

func numeric(v any) (float64, error) {
	switch n := v.(type) {
	case int:
		return float64(n), nil
	case int64:
		return float64(n), nil
	case float64:
		return n, nil
	case json.Number:
		return n.Float64()
	default:
		return 0, errors.New("not numeric")
	}
}
