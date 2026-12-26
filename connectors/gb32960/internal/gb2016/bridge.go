package gb2016

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Bridge receives T-BOX sessions and atomically stores the latest valid report.
// One Bridge process owns each spool directory. VIN admission is NOT authentication.
type Bridge struct {
	Dir      string
	Allowed  map[string]bool
	mu       sync.Mutex
	sessions map[string]net.Conn
}

func (s *Bridge) Serve(ctx context.Context, l net.Listener) error {
	if !filepath.IsAbs(s.Dir) || len(s.Allowed) == 0 {
		return fmt.Errorf("absolute spool directory and nonempty VIN allowlist required")
	}
	for vin := range s.Allowed {
		if !ValidVIN(vin) {
			return fmt.Errorf("invalid allowed VIN")
		}
	}
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	sem := make(chan struct{}, 128)
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	stopped := make(chan struct{})
	defer close(stopped)
	go func() {
		select {
		case <-ctx.Done():
			_ = l.Close()
		case <-stopped:
		}
	}()
	for {
		c, e := l.Accept()
		if e != nil {
			if ctx.Err() != nil {
				return nil
			}
			return e
		}
		select {
		case sem <- struct{}{}:
		default:
			_ = c.Close()
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			defer c.Close()
			done := make(chan struct{})
			defer close(done)
			go func() {
				select {
				case <-ctx.Done():
					_ = c.Close()
				case <-done:
				}
			}()
			if err := s.Handle(c); err != nil && !errors.Is(err, io.EOF) && ctx.Err() == nil {
				log.Printf("GB32960 session rejected: %v", err)
			}
		}()
	}
}
func (s *Bridge) Handle(c net.Conn) error {
	vin := ""
	defer func() {
		s.mu.Lock()
		if s.sessions[vin] == c {
			delete(s.sessions, vin)
		}
		s.mu.Unlock()
	}()
	for {
		_ = c.SetDeadline(time.Now().Add(180 * time.Second))
		f, e := Read(c)
		if e != nil {
			return e
		}
		if !s.Allowed[f.VIN] {
			return fmt.Errorf("VIN is not allowed")
		}
		if vin != "" && vin != f.VIN {
			return fmt.Errorf("VIN changed within session")
		}
		if f.Command == 1 {
			if e = f.ValidateLogin(); e != nil {
				return e
			}
			s.mu.Lock()
			if s.sessions == nil {
				s.sessions = map[string]net.Conn{}
			}
			old := s.sessions[f.VIN]
			s.sessions[f.VIN] = c
			s.mu.Unlock()
			if old != nil && old != c {
				_ = old.Close()
			}
			vin = f.VIN
		} else {
			if vin == "" {
				return fmt.Errorf("vehicle login required before reports")
			}
			switch f.Command {
			case 2, 3:
				if _, _, e = f.Telemetry(); e != nil {
					return e
				}
				s.mu.Lock()
				if s.sessions[vin] != c {
					s.mu.Unlock()
					return fmt.Errorf("session superseded")
				}
				e = s.store(f)
				s.mu.Unlock()
				if e != nil {
					return e
				}
				// Appendix B real-time/reissued reports have no positive response.
				continue
			case 4:
				if len(f.Data) != 8 {
					return fmt.Errorf("invalid logout length")
				}
				if _, e = ParseTime(f.Data); e != nil {
					return e
				}
				s.mu.Lock()
				if s.sessions[vin] == c {
					e = os.Remove(filepath.Join(s.Dir, vin+".bin"))
					if os.IsNotExist(e) {
						e = nil
					}
				}
				s.mu.Unlock()
				if e != nil {
					return e
				}
			case 7, 8:
				if len(f.Data) != 0 {
					return fmt.Errorf("heartbeat/time request must have empty payload")
				}
			default:
				return fmt.Errorf("unsupported terminal command %02x", f.Command)
			}
		}
		ack, e := f.Ack(time.Now())
		if e != nil {
			return e
		}
		if _, e = c.Write(ack); e != nil {
			return e
		}
		if f.Command == 4 {
			return nil
		}
	}
}

// store is serialized with session changes. A late replay cannot replace a
// more recent sample, including after bridge restart; equal samples are deduped.
func (s *Bridge) store(f Frame) error {
	_, stamp, e := f.Telemetry()
	if e != nil {
		return e
	}
	if stamp.After(time.Now().Add(5 * time.Minute)) {
		return fmt.Errorf("sample time too far in future")
	}
	path := filepath.Join(s.Dir, f.VIN+".bin")
	if b, err := os.ReadFile(path); err == nil {
		if old, err := Parse(b); err == nil {
			if _, t, err := old.Telemetry(); err == nil && !stamp.After(t) {
				return nil
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	tmp, e := os.CreateTemp(s.Dir, ".gb32960-*")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	if _, e = tmp.Write(f.Raw); e != nil {
		_ = tmp.Close()
		return e
	}
	if e = tmp.Sync(); e != nil {
		_ = tmp.Close()
		return e
	}
	if e = tmp.Close(); e != nil {
		return e
	}
	return os.Rename(tmp.Name(), path)
}
