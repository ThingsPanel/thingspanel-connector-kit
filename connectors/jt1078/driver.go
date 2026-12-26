package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxJT1078Payload = 950

type mediaFrame struct {
	sim       string
	channel   byte
	dataType  byte
	packet    uint16
	stamp     uint64
	payload   uint16
	keyFrame  bool
	completed bool
}

type channelState struct {
	sim        string
	channel    byte
	dataType   byte
	packet     uint16
	stamp      uint64
	payload    uint16
	frames     uint64
	lastSeen   time.Time
	keyFrame   bool
	connRemote string
}

type streamHub struct {
	mu       sync.RWMutex
	listener net.Listener
	channels map[string]channelState
	lastErr  error
}

var hubs = struct {
	sync.Mutex
	m map[string]*streamHub
}{m: map[string]*streamHub{}}

func Schema() map[string]any {
	return map[string]any{
		"type":  "object",
		"title": "JT/T 1078 媒体帧监听接入点",
		"properties": map[string]any{
			"listen_addr":         map[string]any{"type": "string", "title": "TCP监听地址", "default": ":1078", "description": "终端或上游流媒体网关连接的本机地址，例如 :1078 或 0.0.0.0:1078"},
			"discover_wait_ms":    map[string]any{"type": "integer", "title": "发现等待时间（毫秒）", "default": 2500, "minimum": 0, "maximum": 30000, "description": "等待流入媒体帧以发现在线的 SIM 卡与逻辑通道"},
			"stale_after_seconds": map[string]any{"type": "integer", "title": "在线判定秒数", "default": 30, "minimum": 1, "maximum": 3600},
		},
	}
}

// Discover starts (or reuses) a TCP media receiver and reports channels actually
// observed in valid JT/T 1078 frames. A channel ID is derived from its BCD SIM
// number and logical channel, so it remains stable across reconnects.
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	hub, err := ensureHub(cfg)
	if err != nil {
		return nil, err
	}
	wait := intValue(cfg["discover_wait_ms"], 2500)
	if wait < 0 || wait > 30000 {
		return nil, fmt.Errorf("discover_wait_ms must be between 0 and 30000")
	}
	if wait > 0 {
		timer := time.NewTimer(time.Duration(wait) * time.Millisecond)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	hub.mu.RLock()
	defer hub.mu.RUnlock()
	devices := make([]Device, 0, len(hub.channels))
	for _, s := range hub.channels {
		id := channelID(s.sim, s.channel)
		devices = append(devices, Device{ID: id, Name: fmt.Sprintf("JT1078 %s 通道 %d", s.sim, s.channel), Description: fmt.Sprintf("SIM %s，逻辑通道 %d", s.sim, s.channel)})
	}
	sortDevices(devices)
	return devices, nil
}

// Collect returns channel health derived from real JT/T 1078 media headers.
// It deliberately does not expose payload bytes, decode video, or claim playback.
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	hub, err := ensureHub(cfg)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	stale := intValue(cfg["stale_after_seconds"], 30)
	if stale < 1 || stale > 3600 {
		return nil, fmt.Errorf("stale_after_seconds must be between 1 and 3600")
	}
	now := time.Now()
	out := map[string]map[string]any{}
	hub.mu.RLock()
	defer hub.mu.RUnlock()
	for _, s := range hub.channels {
		age := now.Sub(s.lastSeen)
		out[channelID(s.sim, s.channel)] = map[string]any{
			"online":                  age <= time.Duration(stale)*time.Second,
			"last_frame_age_seconds":  int64(age.Seconds()),
			"last_frame_at":           s.lastSeen.UTC().Format(time.RFC3339Nano),
			"sim_number":              s.sim,
			"logical_channel":         int(s.channel),
			"last_data_type":          int(s.dataType),
			"last_packet_sequence":    int(s.packet),
			"last_media_timestamp_ms": s.stamp,
			"last_payload_bytes":      int(s.payload),
			"observed_packets":        s.frames,
			"last_was_i_frame":        s.keyFrame,
			"tcp_peer":                s.connRemote,
		}
	}
	return out, nil
}

func ensureHub(cfg map[string]any) (*streamHub, error) {
	addr := strings.TrimSpace(value(cfg, "listen_addr"))
	if addr == "" {
		addr = ":1078"
	}
	hubs.Lock()
	defer hubs.Unlock()
	if h := hubs.m[addr]; h != nil {
		return h, nil
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen for JT/T 1078 TCP media at %s: %w", addr, err)
	}
	h := &streamHub{listener: ln, channels: map[string]channelState{}}
	hubs.m[addr] = h
	go h.acceptLoop()
	return h, nil
}

func (h *streamHub) acceptLoop() {
	for {
		conn, err := h.listener.Accept()
		if err != nil {
			h.mu.Lock()
			h.lastErr = err
			h.mu.Unlock()
			return
		}
		go h.readConnection(conn)
	}
}

func (h *streamHub) readConnection(conn net.Conn) {
	defer conn.Close()
	buf := make([]byte, 32*1024)
	var pending []byte
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			pending = append(pending, buf[:n]...)
			for {
				frame, consumed, parseErr := nextFrame(pending)
				if errors.Is(parseErr, errNeedMore) {
					break
				}
				if parseErr != nil {
					pending = pending[consumed:]
					continue
				}
				pending = pending[consumed:]
				h.observe(frame, conn.RemoteAddr().String())
			}
			if len(pending) > 64*1024 {
				pending = pending[len(pending)-7:]
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				h.mu.Lock()
				h.lastErr = err
				h.mu.Unlock()
			}
			return
		}
	}
}

var errNeedMore = errors.New("need more bytes")

// nextFrame extracts one 1078 stream packet from a TCP byte stream. The spec's
// TCP transport has no outer record framing, so resynchronization uses 0x30316364.
func nextFrame(b []byte) (mediaFrame, int, error) {
	if len(b) < 4 {
		return mediaFrame{}, 0, errNeedMore
	}
	magic := []byte{0x30, 0x31, 0x63, 0x64}
	start := -1
	for i := 0; i+4 <= len(b); i++ {
		if b[i] == magic[0] && b[i+1] == magic[1] && b[i+2] == magic[2] && b[i+3] == magic[3] {
			start = i
			break
		}
	}
	if start < 0 {
		return mediaFrame{}, len(b) - 3, fmt.Errorf("JT/T 1078 sync marker not found")
	}
	if start > 0 {
		return mediaFrame{}, start, fmt.Errorf("discard bytes before JT/T 1078 sync marker")
	}
	if len(b) < 16 {
		return mediaFrame{}, 0, errNeedMore
	}
	if b[4]>>6 != 2 || b[4]&0x3f != 1 {
		return mediaFrame{}, 1, fmt.Errorf("invalid JT/T 1078 RTP header flags")
	}
	dt := b[15] >> 4
	if dt > 4 {
		return mediaFrame{}, 1, fmt.Errorf("invalid JT/T 1078 data type %d", dt)
	}
	// Video packets carry timestamp + two frame intervals. Audio carries only
	// timestamp. Transparent packets omit timestamp and both intervals.
	lengthAt, timestampAt := 16, -1
	switch dt {
	case 0, 1, 2:
		lengthAt, timestampAt = 28, 16
	case 3:
		lengthAt, timestampAt = 24, 16
	case 4:
		lengthAt = 16
	}
	if len(b) < lengthAt+2 {
		return mediaFrame{}, 0, errNeedMore
	}
	length := int(b[lengthAt])<<8 | int(b[lengthAt+1])
	if length > maxJT1078Payload {
		return mediaFrame{}, 1, fmt.Errorf("JT/T 1078 payload length %d exceeds %d", length, maxJT1078Payload)
	}
	if len(b) < lengthAt+2+length {
		return mediaFrame{}, 0, errNeedMore
	}
	sim, ok := decodeBCD(b[8:14])
	if !ok {
		return mediaFrame{}, 1, fmt.Errorf("invalid BCD SIM number")
	}
	var timestamp uint64
	if timestampAt >= 0 {
		for i := timestampAt; i < timestampAt+8; i++ {
			timestamp = timestamp<<8 | uint64(b[i])
		}
	}
	return mediaFrame{sim: sim, channel: b[14], dataType: dt, packet: uint16(b[6])<<8 | uint16(b[7]), stamp: timestamp, payload: uint16(length), keyFrame: dt == 0, completed: b[5]&0x80 != 0}, lengthAt + 2 + length, nil
}

func decodeBCD(b []byte) (string, bool) {
	var sb strings.Builder
	for _, v := range b {
		for _, n := range []byte{v >> 4, v & 0x0f} {
			if n > 9 {
				return "", false
			}
			sb.WriteByte('0' + n)
		}
	}
	return sb.String(), true
}

func (h *streamHub) observe(f mediaFrame, peer string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	id := channelID(f.sim, f.channel)
	s := h.channels[id]
	s.sim, s.channel, s.dataType, s.packet, s.stamp = f.sim, f.channel, f.dataType, f.packet, f.stamp
	s.payload, s.lastSeen, s.keyFrame, s.connRemote = f.payload, time.Now(), f.keyFrame, peer
	s.frames++
	h.channels[id] = s
}

func channelID(sim string, channel byte) string {
	return "jt1078-" + sim + "-ch-" + strconv.Itoa(int(channel))
}
func intValue(v any, fallback int) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	case jsonNumber:
		i, err := strconv.Atoi(string(x))
		if err == nil {
			return i
		}
	}
	return fallback
}

type jsonNumber string

func sortDevices(ds []Device) {
	for i := 1; i < len(ds); i++ {
		for j := i; j > 0 && ds[j].ID < ds[j-1].ID; j-- {
			ds[j], ds[j-1] = ds[j-1], ds[j]
		}
	}
}
