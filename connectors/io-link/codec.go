package main

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

type Field struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	BitOffset int      `json:"bit_offset"`
	BitLength int      `json:"bit_length"`
	Scale     *float64 `json:"scale,omitempty"`
	Offset    float64  `json:"offset,omitempty"`
}
type Layout struct {
	VendorID, DeviceID, BitLength int
	Fields                        []Field
}

var fieldName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

func (l *Layout) validate() error {
	if l.VendorID < 1 || l.VendorID > 65535 || l.DeviceID < 1 || l.DeviceID > 16777215 {
		return errors.New("decoder requires vendor_id 1..65535 and device_id 1..16777215")
	}
	if l.BitLength < 1 || l.BitLength > 256 || len(l.Fields) == 0 {
		return errors.New("layout needs bit_length 1..256 and at least one field")
	}
	names := map[string]bool{}
	bits := make([]bool, l.BitLength)
	for _, f := range l.Fields {
		if !fieldName.MatchString(f.Name) || strings.HasPrefix(f.Name, "iol_") || names[f.Name] {
			return fmt.Errorf("invalid, reserved (iol_) or duplicate field name %q", f.Name)
		}
		names[f.Name] = true
		if f.BitOffset < 0 || f.BitLength < 1 || f.BitLength > 64 || f.BitOffset > l.BitLength-f.BitLength {
			return fmt.Errorf("field %s outside process data", f.Name)
		}
		switch f.Type {
		case "IntegerT", "UIntegerT":
		case "BooleanT":
			if f.BitLength != 1 || f.Scale != nil || f.Offset != 0 {
				return fmt.Errorf("BooleanT %s needs one bit and no scale/offset", f.Name)
			}
		case "Float32T":
			if f.BitLength != 32 {
				return fmt.Errorf("Float32T %s needs 32 bits", f.Name)
			}
		default:
			return fmt.Errorf("unsupported datatype %s", f.Type)
		}
		if math.IsNaN(f.Offset) || math.IsInf(f.Offset, 0) || f.Scale != nil && (math.IsNaN(*f.Scale) || math.IsInf(*f.Scale, 0)) {
			return errors.New("scale and offset must be finite")
		}
		for bit := f.BitOffset; bit < f.BitOffset+f.BitLength; bit++ {
			if bits[bit] {
				return fmt.Errorf("overlapping field %s", f.Name)
			}
			bits[bit] = true
		}
	}
	return nil
}

// IO-Link offset 0 is the least significant bit of the last transmitted byte.
func readBits(raw []byte, offset, length int) uint64 {
	var value uint64
	for bit := 0; bit < length; bit++ {
		pos := offset + bit
		value |= uint64((raw[len(raw)-1-pos/8]>>uint(pos%8))&1) << uint(bit)
	}
	return value
}
func (l *Layout) Decode(raw []byte) (map[string]any, error) {
	if err := l.validate(); err != nil {
		return nil, err
	}
	if len(raw) != (l.BitLength+7)/8 {
		return nil, fmt.Errorf("process data length is %d bytes; layout requires %d bits", len(raw), l.BitLength)
	}
	out := map[string]any{}
	for _, f := range l.Fields {
		u := readBits(raw, f.BitOffset, f.BitLength)
		var v any
		var numeric float64
		switch f.Type {
		case "BooleanT":
			out[f.Name] = u != 0
			continue
		case "Float32T":
			numeric = float64(math.Float32frombits(uint32(u)))
			v = numeric
		case "UIntegerT":
			numeric = float64(u)
			v = u
			if u > 1<<53-1 {
				v = strconv.FormatUint(u, 10)
			}
		case "IntegerT":
			i := int64(u)
			if f.BitLength < 64 && u&(uint64(1)<<uint(f.BitLength-1)) != 0 {
				i = int64(u | (^uint64(0) << uint(f.BitLength)))
			}
			numeric = float64(i)
			v = i
			if i > 1<<53-1 || i < -(1<<53-1) {
				v = strconv.FormatInt(i, 10)
			}
		}
		if math.IsNaN(numeric) || math.IsInf(numeric, 0) {
			return nil, fmt.Errorf("field %s contains non-finite float", f.Name)
		}
		if f.Scale != nil || f.Offset != 0 {
			if _, isWide := v.(string); isWide {
				return nil, fmt.Errorf("field %s cannot scale integer outside exact JSON numeric range", f.Name)
			}
			scale := 1.0
			if f.Scale != nil {
				scale = *f.Scale
			}
			numeric = numeric*scale + f.Offset
			if math.IsNaN(numeric) || math.IsInf(numeric, 0) {
				return nil, fmt.Errorf("field %s scaling overflow", f.Name)
			}
			v = numeric
		}
		out[f.Name] = v
	}
	return out, nil
}
