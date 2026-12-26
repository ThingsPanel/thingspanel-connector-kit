package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"
)

// A local protocol probe uses the same functions as the SDK, without binding or
// publishing anything. It is also useful with the reproducible offline fixture.
func runProbe() (bool, error) {
	config := flag.String("probe-config", "", "read-only protocol probe: access-point JSON file")
	action := flag.String("action", "both", "probe action: discover, collect, both")
	limit := flag.Duration("probe-timeout", 15*time.Second, "whole probe deadline")
	flag.Parse()
	if *config == "" {
		return false, nil
	}
	if *action != "discover" && *action != "collect" && *action != "both" {
		return true, fmt.Errorf("invalid probe action %q", *action)
	}
	b, err := os.ReadFile(*config)
	if err != nil {
		return true, err
	}
	var cfg map[string]any
	if err = json.Unmarshal(b, &cfg); err != nil {
		return true, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), *limit)
	defer cancel()
	out := map[string]any{}
	if *action != "collect" {
		d, e := Discover(ctx, cfg)
		if e != nil {
			return true, e
		}
		out["devices"] = d
	}
	if *action != "discover" {
		v, e := Collect(ctx, cfg)
		if e != nil {
			return true, e
		}
		out["telemetry"] = v
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return true, enc.Encode(out)
}
