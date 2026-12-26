// Package labship supplies configured peer discovery for SHIP connections.
// Only mDNS is replaced: TLS, certificate SKI validation, SHIP and SPINE remain
// the unmodified enbility protocol stack.
package labship

import (
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"

	shipapi "github.com/enbility/ship-go/api"
)

type Discovery struct {
	Address, SKI string
	mu           sync.Mutex
	report       shipapi.MdnsReportInterface
	stop         chan struct{}
	once         sync.Once
}

func (d *Discovery) Start(report shipapi.MdnsReportInterface) error {
	if d.Address != "" {
		if _, _, err := net.SplitHostPort(d.Address); err != nil {
			return fmt.Errorf("configured SHIP address: %w", err)
		}
	}
	d.mu.Lock()
	d.report = report
	d.stop = make(chan struct{})
	d.mu.Unlock()
	if d.Address != "" {
		go func() {
			ticker := time.NewTicker(250 * time.Millisecond)
			defer ticker.Stop()
			d.RequestMdnsEntries()
			for {
				select {
				case <-d.stop:
					return
				case <-ticker.C:
					d.RequestMdnsEntries()
				}
			}
		}()
	}
	return nil
}
func (d *Discovery) Shutdown() {
	d.once.Do(func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.stop != nil {
			close(d.stop)
		}
	})
}
func (d *Discovery) AnnounceMdnsEntry() error { return nil }
func (d *Discovery) UnannounceMdnsEntry()     {}
func (d *Discovery) SetAutoAccept(bool)       {}
func (d *Discovery) RequestMdnsEntries() {
	d.mu.Lock()
	report := d.report
	d.mu.Unlock()
	if report == nil || d.Address == "" {
		return
	}
	host, portString, err := net.SplitHostPort(d.Address)
	if err != nil {
		return
	}
	port, err := strconv.Atoi(portString)
	if err != nil {
		return
	}
	entry := &shipapi.MdnsEntry{Name: "Configured EEBUS peer", Ski: d.SKI, Identifier: "configured-eebus-peer", Path: "/ship/", Host: host, Port: port}
	report.ReportMdnsEntries(map[string]*shipapi.MdnsEntry{d.SKI: entry}, true)
}
