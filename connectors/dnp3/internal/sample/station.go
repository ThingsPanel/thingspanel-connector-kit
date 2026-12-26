// Package sample supplies a deterministic local DNP3 outstation for offline
// demonstrations and integration tests. It is not used by the production driver.
package sample

import (
	"github.com/otfabric/go-dnp3/app"
	"github.com/otfabric/go-dnp3/server"
)

func New() (*server.Server, error) {
	s, err := server.New(server.WithAddress(10), server.WithMasters(1))
	if err != nil {
		return nil, err
	}
	db := s.Database()
	for _, p := range []struct {
		index     uint32
		value     float64
		variation uint8
		flags     app.Flags
	}{
		{0, 230.5, 5, app.FlagOnline}, {7, -12.25, 6, app.FlagOnline | app.FlagCommLost},
	} {
		if err := db.AddAnalogInput(p.index, server.PointConfig{StaticVariation: p.variation}, app.Analog{Value: p.value, Flags: p.flags}); err != nil {
			s.Close()
			return nil, err
		}
	}
	for _, p := range []struct {
		index     uint32
		value     bool
		variation uint8
	}{{0, true, 2}, {9, false, 1}} {
		if err := db.AddBinaryInput(p.index, server.PointConfig{StaticVariation: p.variation}, app.Binary{Value: p.value, Flags: app.FlagOnline}); err != nil {
			s.Close()
			return nil, err
		}
	}
	return s, nil
}
