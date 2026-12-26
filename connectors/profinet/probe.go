package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"
)

// runProbe is an explicit local diagnostic path; it never registers or reports
// devices to ThingsPanel. Both calls use exactly the same access-point config.
func runProbe(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("profinet-probe", flag.ContinueOnError)
	path := flags.String("probe-config", "", "read-only S7 access-point JSON path")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *path == "" || len(flags.Args()) > 0 {
		return fmt.Errorf("usage: profinet -probe-config access-point.json")
	}
	b, err := os.ReadFile(*path)
	if err != nil {
		return err
	}
	var cfg map[string]any
	if err := json.Unmarshal(b, &cfg); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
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
