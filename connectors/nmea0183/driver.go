package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

const defaultReadTimeout = 3 * time.Second
const sentenceQuietWindow = 150 * time.Millisecond

// Schema describes one TCP stream that emits standard NMEA 0183 sentences.
func Schema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"host", "port"},
		"properties": map[string]any{
			"host":            map[string]any{"type": "string", "title": "TCP 主机", "description": "NMEA 0183 TCP 服务端的主机名或 IP 地址"},
			"port":            map[string]any{"type": "integer", "title": "TCP 端口", "minimum": 1, "maximum": 65535},
			"read_timeout_ms": map[string]any{"type": "integer", "title": "采集窗口（毫秒）", "default": 3000, "minimum": 100, "maximum": 30000},
		},
	}
}

// Discover verifies the stream and exposes its access point as one stable device.
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	addr, id, timeout, err := endpoint(cfg)
	if err != nil {
		return nil, err
	}
	readCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, err := dialNMEA(readCtx, addr, timeout)
	if err != nil {
		return nil, fmt.Errorf("connect to NMEA TCP endpoint: %w", err)
	}
	defer conn.Close()
	if _, err := readReadings(readCtx, conn); err != nil {
		return nil, fmt.Errorf("no valid GGA or RMC sentence received: %w", err)
	}
	return []Device{{ID: id, Name: "NMEA 0183 " + id, Description: "TCP NMEA 0183 GGA/RMC receiver"}}, nil
}

// Collect reads and validates a fresh sample from the same access point. The
// runtime associates the returned stable endpoint ID with each platform binding.
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	addr, id, timeout, err := endpoint(cfg)
	if err != nil {
		return nil, err
	}
	readCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, err := dialNMEA(readCtx, addr, timeout)
	if err != nil {
		return nil, fmt.Errorf("connect to NMEA TCP endpoint: %w", err)
	}
	defer conn.Close()
	data, err := readReadings(readCtx, conn)
	if err != nil {
		return nil, err
	}
	return map[string]map[string]any{id: data}, nil
}

func endpoint(cfg map[string]any) (addr, id string, timeout time.Duration, err error) {
	host, _ := cfg["host"].(string)
	host = strings.TrimSpace(host)
	if host == "" || strings.ContainsAny(host, "\r\n\x00") {
		return "", "", 0, fmt.Errorf("host must be a non-empty TCP hostname or IP")
	}
	port, ok := integer(cfg["port"])
	if !ok || port < 1 || port > 65535 {
		return "", "", 0, fmt.Errorf("port must be an integer from 1 to 65535")
	}
	timeout = defaultReadTimeout
	if raw, exists := cfg["read_timeout_ms"]; exists {
		ms, valid := integer(raw)
		if !valid || ms < 100 || ms > 30000 {
			return "", "", 0, fmt.Errorf("read_timeout_ms must be an integer from 100 to 30000")
		}
		timeout = time.Duration(ms) * time.Millisecond
	}
	addr = net.JoinHostPort(host, strconv.Itoa(port))
	return addr, "tcp://" + addr, timeout, nil
}

func integer(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int32:
		return int(n), true
	case int64:
		return int(n), true
	case float64: // JSON-decoded configuration values
		if n == float64(int(n)) {
			return int(n), true
		}
	}
	return 0, false
}

func dialNMEA(ctx context.Context, addr string, timeout time.Duration) (net.Conn, error) {
	return (&net.Dialer{Timeout: timeout}).DialContext(ctx, "tcp", addr)
}

func readReadings(ctx context.Context, conn net.Conn) (map[string]any, error) {
	deadline := time.Now().Add(defaultReadTimeout)
	if d, ok := ctx.Deadline(); ok {
		deadline = d
	}
	if err := conn.SetReadDeadline(deadline); err != nil {
		return nil, err
	}
	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 256), 4096)
	data := map[string]any{}
	validSentence := false
	for scanner.Scan() {
		fields, err := parseSentence(scanner.Text())
		if err != nil {
			continue // Ignore noise and bad checksums while listening for a usable fix.
		}
		kind := fields[0][len(fields[0])-3:]
		switch kind {
		case "GGA":
			applyGGA(data, fields)
			validSentence = true
		case "RMC":
			applyRMC(data, fields)
			validSentence = true
		}
		if validSentence {
			// Read a short burst so adjacent GGA/RMC lines are combined, then stop
			// waiting on a receiver that emits only one sentence per interval.
			quietDeadline := time.Now().Add(sentenceQuietWindow)
			if quietDeadline.Before(deadline) {
				_ = conn.SetReadDeadline(quietDeadline)
			}
		}
	}
	if err := scanner.Err(); err != nil && !isTimeout(err) && !errors.Is(err, net.ErrClosed) && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("read NMEA TCP stream: %w", err)
	}
	if !validSentence {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("stream ended before a valid GGA or RMC sentence")
	}
	return data, nil
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// parseSentence returns the talker+formatter and comma-separated payload after
// checking the XOR checksum over bytes between '$' and '*'.
func parseSentence(line string) ([]string, error) {
	line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
	if len(line) < 7 || line[0] != '$' {
		return nil, fmt.Errorf("sentence must start with $")
	}
	star := strings.LastIndexByte(line, '*')
	if star < 2 || star+3 != len(line) {
		return nil, fmt.Errorf("sentence must end with a two-digit checksum")
	}
	expected, err := strconv.ParseUint(line[star+1:], 16, 8)
	if err != nil {
		return nil, fmt.Errorf("invalid checksum: %w", err)
	}
	var actual byte
	for i := 1; i < star; i++ {
		actual ^= line[i]
	}
	if actual != byte(expected) {
		return nil, fmt.Errorf("checksum mismatch")
	}
	fields := strings.Split(line[1:star], ",")
	if len(fields[0]) != 5 {
		return nil, fmt.Errorf("invalid sentence formatter")
	}
	kind := fields[0][2:]
	if kind != "GGA" && kind != "RMC" {
		return nil, fmt.Errorf("unsupported sentence")
	}
	if len(fields) < 10 {
		return nil, fmt.Errorf("%s sentence has too few fields", kind)
	}
	return fields, nil
}

func applyGGA(data map[string]any, f []string) {
	if len(f) < 10 {
		return
	}
	data["sentence"] = "GGA"
	data["utc_time"] = f[1]
	quality, _ := strconv.Atoi(f[6])
	data["fix_quality"] = quality
	data["fix_valid"] = quality > 0
	if v, ok := parseCoordinate(f[2], f[3], true); ok {
		data["latitude"] = v
	}
	if v, ok := parseCoordinate(f[4], f[5], false); ok {
		data["longitude"] = v
	}
	if n, err := strconv.Atoi(f[7]); err == nil {
		data["satellites"] = n
	}
	if n, err := strconv.ParseFloat(f[8], 64); err == nil {
		data["hdop"] = n
	}
	if n, err := strconv.ParseFloat(f[9], 64); err == nil {
		data["altitude_m"] = n
	}
}

func applyRMC(data map[string]any, f []string) {
	if len(f) < 10 {
		return
	}
	data["sentence"] = "RMC"
	data["utc_time"] = f[1]
	data["fix_valid"] = f[2] == "A"
	if v, ok := parseCoordinate(f[3], f[4], true); ok {
		data["latitude"] = v
	}
	if v, ok := parseCoordinate(f[5], f[6], false); ok {
		data["longitude"] = v
	}
	if n, err := strconv.ParseFloat(f[7], 64); err == nil {
		data["speed_knots"] = n
	}
	if n, err := strconv.ParseFloat(f[8], 64); err == nil {
		data["course_deg"] = n
	}
	data["utc_date"] = f[9]
}

func parseCoordinate(raw, hemisphere string, latitude bool) (float64, bool) {
	if raw == "" {
		return 0, false
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, false
	}
	degrees := float64(int(value / 100))
	minutes := value - degrees*100
	if minutes < 0 || minutes >= 60 {
		return 0, false
	}
	result := degrees + minutes/60
	if latitude {
		if degrees > 90 || (hemisphere != "N" && hemisphere != "S") {
			return 0, false
		}
		if hemisphere == "S" {
			result = -result
		}
	} else {
		if degrees > 180 || (hemisphere != "E" && hemisphere != "W") {
			return 0, false
		}
		if hemisphere == "W" {
			result = -result
		}
	}
	return result, true
}
