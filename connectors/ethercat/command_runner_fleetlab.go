//go:build fleetlab

package main

import (
	"context"
	"errors"
	"strings"
)

// fleetlab substitutes unavailable IgH master hardware at the CLI transport boundary.
// Discover and Collect still execute production parsing, command construction,
// type conversion, and scaling over IgH CLI response text.
type fleetlabRunner struct{}

const fleetlabSlaves = "1  5555:0  OP  +  EL3162  Analog Input Simulator\n"

func (fleetlabRunner) Run(ctx context.Context, _ string, args ...string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	joined := strings.Join(args, " ")
	if strings.HasSuffix(joined, " slaves") {
		return []byte(fleetlabSlaves), nil
	}
	if strings.Contains(joined, " upload ") && strings.Contains(joined, "0x2000 0x01") {
		return []byte("125\n"), nil
	}
	return nil, errors.New("fleetlab IgH simulator received unsupported command")
}

var runCommand commandRunner = fleetlabRunner{}
