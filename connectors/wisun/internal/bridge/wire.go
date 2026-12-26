// Package bridge defines the versioned read-only wsbrd property bridge.
package bridge

import (
	"encoding/json"
	"fmt"
	"github.com/godbus/dbus/v5"
)

const Path = "/v1/wsbr/snapshot"

var Names = []string{"HwAddress", "Nodes", "WisunNetworkName", "WisunPanId", "WisunSize", "WisunDomain", "WisunMode", "WisunClass", "WisunPhyModeId", "WisunChanPlanId", "WisunFanVersion"}

type Field struct {
	Signature string          `json:"signature"`
	Value     json.RawMessage `json:"value"`
}
type Node struct {
	EUI64      []byte           `json:"eui64"`
	Properties map[string]Field `json:"properties"`
}
type Snapshot struct {
	Version    int              `json:"version"`
	Properties map[string]Field `json:"properties"`
}
type dbusNode struct {
	EUI64      []byte
	Properties map[string]dbus.Variant
}

func Encode(v dbus.Variant) (Field, error) {
	f := Field{Signature: v.Signature().String()}
	var err error
	if f.Signature == "a(aya{sv})" {
		var nodes []dbusNode
		if err = dbus.Store([]any{v.Value()}, &nodes); err != nil {
			return f, err
		}
		out := []Node{}
		for _, n := range nodes {
			w := Node{EUI64: n.EUI64, Properties: map[string]Field{}}
			for k, val := range n.Properties {
				switch k {
				case "node_role", "is_border_router", "is_authenticated", "is_neighbor", "rssi", "lqi", "rsl", "rsl_adv", "pom", "mdr_cmd_capable", "eapol_target", "ipv6", "parent":
				default:
					continue
				}
				field, e := Encode(val)
				if e != nil {
					return f, e
				}
				w.Properties[k] = field
			}
			out = append(out, w)
		}
		f.Value, err = json.Marshal(out)
	} else {
		f.Value, err = json.Marshal(v.Value())
	}
	return f, err
}
func Decode(f Field) (dbus.Variant, error) {
	var dst any
	switch f.Signature {
	case "s":
		dst = new(string)
	case "b":
		dst = new(bool)
	case "y":
		dst = new(byte)
	case "q":
		dst = new(uint16)
	case "u":
		dst = new(uint32)
	case "i":
		dst = new(int32)
	case "ay":
		dst = new([]byte)
	case "aay":
		dst = new([][]byte)
	case "a(aya{sv})":
		var nodes []Node
		if err := json.Unmarshal(f.Value, &nodes); err != nil {
			return dbus.Variant{}, err
		}
		out := [][]any{}
		for _, n := range nodes {
			p := map[string]dbus.Variant{}
			for k, v := range n.Properties {
				d, e := Decode(v)
				if e != nil {
					return dbus.Variant{}, e
				}
				p[k] = d
			}
			out = append(out, []any{n.EUI64, p})
		}
		return dbus.MakeVariantWithSignature(out, dbus.ParseSignatureMust("a(aya{sv})")), nil
	default:
		return dbus.Variant{}, fmt.Errorf("unsupported property signature %q", f.Signature)
	}
	if err := json.Unmarshal(f.Value, dst); err != nil {
		return dbus.Variant{}, err
	}
	if string(f.Value) == "null" {
		return dbus.Variant{}, fmt.Errorf("null property value")
	}
	// JSON decoding into pointers preserves integer ranges and exact D-Bus types.
	switch p := dst.(type) {
	case *string:
		return dbus.MakeVariant(*p), nil
	case *bool:
		return dbus.MakeVariant(*p), nil
	case *byte:
		return dbus.MakeVariant(*p), nil
	case *uint16:
		return dbus.MakeVariant(*p), nil
	case *uint32:
		return dbus.MakeVariant(*p), nil
	case *int32:
		return dbus.MakeVariant(*p), nil
	case *[]byte:
		return dbus.MakeVariant(*p), nil
	case *[][]byte:
		return dbus.MakeVariant(*p), nil
	}
	return dbus.Variant{}, fmt.Errorf("invalid property")
}
