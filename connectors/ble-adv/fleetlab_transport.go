//go:build fleetlab

package main

import (
	"context"
	"fmt"
)

// scanAdvertisements substitutes only the physical radio boundary. The fixed
// raw manufacturer bytes flow through the production Discover/Collect and
// iBeacon parser paths, so lab telemetry is not fabricated after parsing.
func scanAdvertisements(ctx context.Context, cfg map[string]any) ([]Advertisement, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	timeout := configNumber(cfg, "scan_timeout", 5)
	if timeout < 1 || timeout > 60 {
		return nil, fmt.Errorf("scan_timeout must be between 1 and 60 seconds")
	}
	return []Advertisement{{
		Address:      "c0:ff:ee:00:00:01",
		Name:         "Lab iBeacon",
		RSSI:         -57,
		Manufacturer: map[string]string{"76": "0215e2c56db5dffb48d2b060d0f5a71096e0002a0007c5"},
	}}, nil
}
