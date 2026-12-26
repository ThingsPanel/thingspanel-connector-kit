package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const maxIODDBytes = 4 << 20

type xmlNode struct {
	name     xml.Name
	attrs    []xml.Attr
	children []*xmlNode
}

func (n *xmlNode) attr(name string) string {
	for _, a := range n.attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}
func (n *xmlNode) child(name string) *xmlNode {
	for _, c := range n.children {
		if c.name.Local == name {
			return c
		}
	}
	return nil
}
func (n *xmlNode) all(name string) []*xmlNode {
	var out []*xmlNode
	for _, c := range n.children {
		if c.name.Local == name {
			out = append(out, c)
		}
	}
	return out
}
func (n *xmlNode) number(name string) (int, error) {
	v, err := strconv.Atoi(n.attr(name))
	if err != nil {
		return 0, fmt.Errorf("%s requires integer %s", n.name.Local, name)
	}
	return v, nil
}

// Standard-library XML parser with explicit resource bounds; no XSD/entity fetching.
func parseXML(raw []byte) (*xmlNode, error) {
	if len(raw) > maxIODDBytes {
		return nil, errors.New("IODD exceeds 4 MiB")
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var root *xmlNode
	var stack []*xmlNode
	count := 0
	for {
		token, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errors.New("invalid IODD XML")
		}
		switch t := token.(type) {
		case xml.StartElement:
			count++
			if count > 50000 || len(stack) >= 64 {
				return nil, errors.New("IODD XML node/depth limit exceeded")
			}
			n := &xmlNode{name: t.Name, attrs: t.Attr}
			if len(stack) == 0 {
				if root != nil {
					return nil, errors.New("multiple XML roots")
				}
				root = n
			} else {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, n)
			}
			stack = append(stack, n)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.Directive:
			return nil, errors.New("IODD XML directives/DTDs are not supported")
		case xml.CharData:
			if len(stack) == 0 && strings.TrimSpace(string(t)) != "" {
				return nil, errors.New("text outside XML root")
			}
		}
	}
	if root == nil || root.name.Local != "IODevice" || root.name.Space != "http://www.io-link.com/IODD/2010/10" {
		return nil, errors.New("expected IODD 1.1 IODevice namespace http://www.io-link.com/IODD/2010/10")
	}
	return root, nil
}
func loadIODD(path, processDataID string) (*Layout, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("iodd_file must be an absolute local XML path")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot open iodd_file")
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxIODDBytes+1))
	if err != nil {
		return nil, errors.New("cannot read iodd_file")
	}
	return parseIODD(raw, processDataID)
}
func parseIODD(raw []byte, processDataID string) (*Layout, error) {
	root, err := parseXML(raw)
	if err != nil {
		return nil, err
	}
	body := root.child("ProfileBody")
	if body == nil {
		return nil, errors.New("IODD has no ProfileBody")
	}
	identity := body.child("DeviceIdentity")
	function := body.child("DeviceFunction")
	if identity == nil || function == nil {
		return nil, errors.New("IODD requires DeviceIdentity and DeviceFunction")
	}
	layout := &Layout{}
	if layout.VendorID, err = identity.number("vendorId"); err != nil {
		return nil, err
	}
	if layout.DeviceID, err = identity.number("deviceId"); err != nil {
		return nil, err
	}
	collection := function.child("ProcessDataCollection")
	if collection == nil {
		return nil, errors.New("IODD has no ProcessDataCollection")
	}
	variants := collection.all("ProcessData")
	var selected *xmlNode
	if processDataID == "" {
		if len(variants) != 1 {
			return nil, errors.New("multiple/no IODD ProcessData layouts: select process_data_id explicitly")
		}
		selected = variants[0]
		if selected.child("Condition") != nil {
			return nil, errors.New("conditional ProcessData requires explicit process_data_id confirmed against device configuration")
		}
	} else {
		for _, p := range variants {
			if p.attr("id") == processDataID {
				if selected != nil {
					return nil, errors.New("duplicate ProcessData id")
				}
				selected = p
			}
		}
		if selected == nil {
			return nil, errors.New("process_data_id not found in IODD")
		}
	}
	pd := selected.child("ProcessDataIn")
	if pd == nil {
		return nil, errors.New("selected IODD layout has no ProcessDataIn")
	}
	if layout.BitLength, err = pd.number("bitLength"); err != nil {
		return nil, err
	}
	definitions := map[string]*xmlNode{}
	if types := function.child("DatatypeCollection"); types != nil {
		for _, typ := range types.children {
			id := typ.attr("id")
			if id == "" {
				return nil, errors.New("IODD datatype without id")
			}
			if definitions[id] != nil {
				return nil, errors.New("duplicate IODD datatype id")
			}
			definitions[id] = typ
		}
	}
	typ, err := resolveType(pd, definitions)
	if err != nil {
		return nil, err
	}
	kind := typ.attr("type")
	if kind == "RecordT" {
		bits, err := typ.number("bitLength")
		if err != nil {
			return nil, err
		}
		if bits != layout.BitLength {
			return nil, errors.New("IODD record and ProcessDataIn bitLength disagree")
		}
		subs := map[int]bool{}
		for _, item := range typ.all("RecordItem") {
			sub, err := item.number("subindex")
			if err != nil || sub < 1 || sub > 255 || subs[sub] {
				return nil, errors.New("invalid/duplicate RecordItem subindex")
			}
			subs[sub] = true
			offset, err := item.number("bitOffset")
			if err != nil {
				return nil, err
			}
			simple, err := resolveType(item, definitions)
			if err != nil {
				return nil, err
			}
			field, err := ioddField(simple, fmt.Sprintf("pd_%d", sub), offset)
			if err != nil {
				return nil, err
			}
			layout.Fields = append(layout.Fields, field)
		}
	} else {
		field, err := ioddField(typ, "pd_value", 0)
		if err != nil {
			return nil, err
		}
		if field.BitLength != layout.BitLength {
			return nil, errors.New("IODD scalar and ProcessDataIn bitLength disagree")
		}
		layout.Fields = []Field{field}
	}
	if err = layout.validate(); err != nil {
		return nil, err
	}
	return layout, nil
}
func resolveType(parent *xmlNode, definitions map[string]*xmlNode) (*xmlNode, error) {
	var candidate *xmlNode
	for _, child := range parent.children {
		switch child.name.Local {
		case "Datatype", "SimpleDatatype", "DatatypeRef", "SimpleDatatypeRef":
			if candidate != nil {
				return nil, errors.New("ambiguous IODD datatype")
			}
			candidate = child
		}
	}
	if candidate == nil {
		return nil, fmt.Errorf("%s has no supported datatype", parent.name.Local)
	}
	if candidate.name.Local == "DatatypeRef" || candidate.name.Local == "SimpleDatatypeRef" {
		candidate = definitions[candidate.attr("datatypeId")]
		if candidate == nil {
			return nil, errors.New("unresolved IODD datatypeId (external standard definitions are not auto-loaded)")
		}
	}
	return candidate, nil
}
func ioddField(typ *xmlNode, name string, offset int) (Field, error) {
	kind := typ.attr("type")
	var bits int
	var err error
	switch kind {
	case "BooleanT":
		bits = 1
	case "Float32T":
		bits = 32
	case "IntegerT", "UIntegerT":
		bits, err = typ.number("bitLength")
	default:
		return Field{}, fmt.Errorf("unsupported IODD process datatype %q (supported: IntegerT, UIntegerT, BooleanT, Float32T, flat RecordT)", kind)
	}
	if err != nil {
		return Field{}, err
	}
	return Field{Name: name, Type: kind, BitOffset: offset, BitLength: bits}, nil
}
