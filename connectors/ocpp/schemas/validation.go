package schemas

import (
	"bytes"
	"embed"
	"fmt"
	"io"

	"github.com/santhosh-tekuri/jsonschema/v5"
)

// Unmodified OCA schemas distributed with mobilityhouse/ocpp 2.1.0.
//
//go:embed v*/*.json
var schemaFiles embed.FS

var supportedActions = []string{"BootNotification", "Heartbeat", "StatusNotification", "MeterValues"}

func VersionDirectory(protocol string) string {
	switch protocol {
	case "ocpp1.6":
		return "v16"
	case "ocpp2.0.1":
		return "v201"
	case "ocpp2.1":
		return "v21"
	}
	return ""
}

func Compile() (map[string]*jsonschema.Schema, error) {
	out := map[string]*jsonschema.Schema{}
	for _, protocol := range []string{"ocpp1.6", "ocpp2.0.1", "ocpp2.1"} {
		for _, action := range supportedActions {
			for _, response := range []bool{false, true} {
				name := action
				if response {
					name += "Response"
				} else if protocol != "ocpp1.6" {
					name += "Request"
				}
				b, err := schemaFiles.ReadFile(VersionDirectory(protocol) + "/" + name + ".json")
				if err != nil {
					return nil, err
				}
				c := jsonschema.NewCompiler()
				c.AssertFormat = true
				c.LoadURL = func(string) (io.ReadCloser, error) { return nil, fmt.Errorf("external schema references disabled") }
				if err = c.AddResource("schema.json", bytes.NewReader(b)); err != nil {
					return nil, err
				}
				s, err := c.Compile("schema.json")
				if err != nil {
					return nil, err
				}
				key := protocol + "/" + action
				if response {
					key += "Response"
				}
				out[key] = s
			}
		}
	}
	return out, nil
}
