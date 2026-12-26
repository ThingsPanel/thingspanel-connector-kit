package main

import (
	"context"
	"fmt"
	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/gb32960/internal/gb2016"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func Schema() map[string]any {
	return map[string]any{"type": "object", "anyOf": []any{map[string]any{"required": []string{"spool_dir"}}, map[string]any{"required": []string{"tcp_address"}}}, "properties": map[string]any{
		"spool_dir":       map[string]any{"type": "string", "title": "GB32960 接收桥接程序的报文目录（绝对路径）"},
		"tcp_address":     map[string]any{"type": "string", "title": "原始报文 TCP 镜像流（host:port，与报文目录二选一）", "description": "连接已解密的 GB32960 原始上行报文转发端，不是直接拨号连接车载终端"},
		"max_age_seconds": map[string]any{"type": "integer", "title": "采集与接收时间的最大有效期（秒）", "minimum": 1, "maximum": 86400, "default": 120},
	}}
}
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	readings, err := Collect(ctx, cfg)
	if err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(readings))
	for vin := range readings {
		out = append(out, Device{ID: vin, Name: "车辆 " + vin, Description: "GB/T 32960.3-2016，未加密车载终端原始报文"})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	age := 120
	if v, ok := cfg["max_age_seconds"]; ok {
		switch n := v.(type) {
		case int:
			age = n
		case float64:
			age = int(n)
			if float64(age) != n {
				return nil, fmt.Errorf("max_age_seconds must be an integer")
			}
		default:
			return nil, fmt.Errorf("max_age_seconds must be an integer")
		}
	}
	if age < 1 || age > 86400 {
		return nil, fmt.Errorf("max_age_seconds must be 1..86400")
	}
	dir := strings.TrimSpace(value(cfg, "spool_dir"))
	addr := strings.TrimSpace(value(cfg, "tcp_address"))
	if addr != "" {
		if dir != "" {
			return nil, fmt.Errorf("choose spool_dir or tcp_address, not both")
		}
		return collectStream(ctx, addr, time.Duration(age)*time.Second)
	}
	if !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("spool_dir must be an absolute path or provide tcp_address")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read GB32960 spool: %w", err)
	}
	out := map[string]map[string]any{}
	now := time.Now()
	ttl := time.Duration(age) * time.Second
	for _, ent := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if ent.Type()&os.ModeSymlink != 0 || ent.IsDir() || filepath.Ext(ent.Name()) != ".bin" {
			continue
		}
		info, e := ent.Info()
		if e != nil || !info.Mode().IsRegular() || info.Size() > gb2016.MaxFrame || now.Sub(info.ModTime()) > ttl || info.ModTime().After(now.Add(5*time.Minute)) {
			continue
		}
		f, e := os.Open(filepath.Join(dir, ent.Name()))
		if e != nil {
			continue
		}
		raw, e := io.ReadAll(io.LimitReader(f, gb2016.MaxFrame+1))
		_ = f.Close()
		if e != nil {
			continue
		}
		frame, e := gb2016.Parse(raw)
		if e != nil || ent.Name() != frame.VIN+".bin" {
			continue
		}
		data, stamp, e := frame.Telemetry()
		if e != nil || now.Sub(stamp) > ttl || stamp.After(now.Add(5*time.Minute)) {
			continue
		}
		data["received_at"] = info.ModTime().UTC().Format(time.RFC3339Nano)
		out[frame.VIN] = data
	}
	return out, nil
}
