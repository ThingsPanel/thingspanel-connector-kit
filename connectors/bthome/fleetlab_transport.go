//go:build fleetlab

package main

import "context"

// init swaps only the radio/BlueZ boundary. The bytes below are the BTHome v2
// service payload from the public format example, decoded by the production parser.
func init() { scanAdvertisements = scanFleetlabAdvertisements }

func scanFleetlabAdvertisements(ctx context.Context, _ map[string]any) (map[string]advertisement, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return map[string]advertisement{
		"C0:FF:EE:00:00:02": {name: "BTHome-Lab-TH", data: []byte{0x40, 0x02, 0xC4, 0x09, 0x03, 0xBF, 0x13}},
	}, nil
}
