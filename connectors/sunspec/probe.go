package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"time"
)

// probe provides a local diagnostic path through the same production driver.
func probe(path string, out io.Writer) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var cfg map[string]any
	if err = json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	devices, err := Discover(ctx, cfg)
	if err != nil {
		return err
	}
	telemetry, err := Collect(ctx, cfg)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{"devices": devices, "telemetry": telemetry})
}
