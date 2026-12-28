// Copied into a temporary test overlay by verify.sh; no installed plugin code changed.
package tpconfig

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"github.com/ThingsPanel/modbus-protocol-plugin/modbus"
	"math"
	"os"
	"path/filepath"
	"testing"
)

type templateField struct {
	Key          string    `json:"key"`
	Register     uint16    `json:"register"`
	DataType     string    `json:"data_type"`
	WordOrder    string    `json:"word_order"`
	Quantity     uint16    `json:"quantity"`
	FunctionCode byte      `json:"function_code"`
	Scale        float64   `json:"scale"`
	Invalid      []float64 `json:"invalid_raw_values"`
}
type profileData struct {
	Name      string `json:"profile"`
	Slave     int    `json:"default_slave"`
	Transport string `json:"transport"`
	Config    struct {
		ProtocolConfig map[string]interface{} `json:"protocol_config"`
	} `json:"device_config"`
	Fields []templateField `json:"fields"`
}
type templateData struct {
	ID       string        `json:"task_id"`
	Profiles []profileData `json:"profiles"`
}

func makeResponse(slave, fc byte, f templateField, raw float64) []byte {
	var b []byte
	if f.DataType == "coil" {
		b = []byte{byte(raw)}
	} else if f.Quantity == 1 {
		b = make([]byte, 2)
		binary.BigEndian.PutUint16(b, uint16(int64(raw)))
	} else {
		b = make([]byte, 4)
		var bits uint32
		if f.DataType == "float32" {
			bits = math.Float32bits(float32(raw))
		} else {
			bits = uint32(int64(raw))
		}
		binary.BigEndian.PutUint32(b, bits)
		if f.WordOrder == "CDAB" {
			b = []byte{b[2], b[3], b[0], b[1]}
		}
	}
	return append([]byte{slave, fc, byte(len(b))}, b...)
}
func TestTP819ReadOnlyTemplates(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(os.Getenv("TP819_TEMPLATE_DIR"), "T*.json"))
	if err != nil || len(files) != 4 {
		t.Fatalf("files=%v err=%v", files, err)
	}
	for _, fp := range files {
		b, err := os.ReadFile(fp)
		if err != nil {
			t.Fatal(err)
		}
		var d templateData
		if err = json.Unmarshal(b, &d); err != nil {
			t.Fatal(err)
		}
		if d.ID == "T153" {
			continue
		}
		t.Run(d.ID, func(t *testing.T) {
			pointCount := 0
			for _, p := range d.Profiles {
				cfg, err := NewSubDeviceFormConfig(p.Config.ProtocolConfig, fmt.Sprintf("%d", p.Slave))
				if err != nil {
					t.Fatal(p.Name, err)
				}
				if len(cfg.CommandRawList) != len(p.Fields) || cfg.SlaveID != uint8(p.Slave) {
					t.Fatalf("%s config list/slave mismatch", p.Name)
				}
				for j, c := range cfg.CommandRawList {
					f := p.Fields[j]
					pointCount++
					if c.FunctionCode != f.FunctionCode || c.StartingAddress != f.Register || c.Quantity != f.Quantity || c.Endianess != f.WordOrder || c.DataType != f.DataType || c.DataIdetifierListStr != f.Key || c.Interval != 15 {
						t.Fatalf("%s/%s config mismatch %+v", p.Name, f.Key, c)
					}
					if c.FunctionCode != 3 && c.FunctionCode != 4 {
						t.Fatal("write function")
					}
					// Verify request encoder (PDU is zero-based) with actual installed connector constructors.
					var typ modbus.EndianessType = modbus.BigEndian
					if f.WordOrder == "CDAB" {
						typ = modbus.WordByteSwap
					}
					if p.Transport == "rs485" {
						req := modbus.NewRTUCommand(cfg.SlaveID, c.FunctionCode, c.StartingAddress, c.Quantity, typ)
						x, e := req.Serialize()
						if e != nil || len(x) != 8 || x[0] != cfg.SlaveID || x[1] != f.FunctionCode || binary.BigEndian.Uint16(x[2:4]) != f.Register || binary.BigEndian.Uint16(x[4:6]) != f.Quantity {
							t.Fatal(p.Name, f.Key, x, e)
						}
					} else {
						req := modbus.NewTCPCommand(cfg.SlaveID, c.FunctionCode, c.StartingAddress, c.Quantity, typ)
						x, e := req.Serialize()
						if e != nil || len(x) != 12 || x[6] != cfg.SlaveID || x[7] != f.FunctionCode || binary.BigEndian.Uint16(x[8:10]) != f.Register || binary.BigEndian.Uint16(x[10:12]) != f.Quantity {
							t.Fatal(p.Name, f.Key, x, e)
						}
					}
					vals := []float64{0, 1234}
 if f.Key == "battery_soc" || f.Key == "bms1_soc" {vals=[]float64{0,1,99,100}}
					if f.DataType == "coil" {
						vals = []float64{0, 1}
					}
					if f.DataType == "int32" && f.Key != "battery_soc" {
						vals = append(vals, -123456, 12345678)
					} else if f.DataType == "int16" {
						vals = append(vals, -1234)
					} else if f.DataType == "uint32" {
						vals = append(vals, 87654321, 3000000000)
					} else if f.DataType == "float32" && f.Key != "battery_soc" {
						vals = append(vals, -12.5, 12.25)
					}
					for _, raw := range vals {
						pdu := makeResponse(cfg.SlaveID, c.FunctionCode, f, raw)
						req := modbus.NewTCPCommand(cfg.SlaveID, c.FunctionCode, c.StartingAddress, c.Quantity, typ)
						wire := make([]byte, 6)
						binary.BigEndian.PutUint16(wire[:2], req.RequestTransactionID)
						binary.BigEndian.PutUint16(wire[4:6], uint16(len(pdu)))
						wire = append(wire, pdu...)
						parsed, pe := req.ParseTCPResponse(wire)
						if pe != nil {
							t.Fatal(pe)
						}
						if _, e := req.ParseTCPResponse(wire[:len(wire)-1]); e == nil {
							t.Fatal("accepted truncated MBAP")
						}
						out, e := c.Serialize(parsed)
						if e != nil {
							t.Fatalf("%s %s raw %v: %v", p.Name, f.Key, raw, e)
						}
						v, ok := out[f.Key].(float64)
						if !ok || math.Abs(v-raw*f.Scale) > 1e-7*math.Max(1, math.Abs(raw*f.Scale)) {
							t.Fatalf("%s/%s raw %v got %v expected %v", p.Name, f.Key, raw, out, raw*f.Scale)
						}
					}
					if f.DataType == "float32" {
     for _, raw := range []float64{math.NaN(),math.Inf(1),math.Inf(-1)} {
      out,e := c.Serialize(makeResponse(cfg.SlaveID,c.FunctionCode,f,raw)); if e==nil || out!=nil {t.Fatalf("%s/%s nonfinite %v accepted",p.Name,f.Key,raw)}
     }
    }
    if f.DataType == "coil" {
      for _, raw := range []float64{254, 255} {
							o, e := c.Serialize(makeResponse(cfg.SlaveID, c.FunctionCode, f, raw))
							if e != nil || o[f.Key] != float64(int(raw)&1) {
								t.Fatal("FC02 first-bit mapping", o, e)
							}
						}
					}
					if out, e := c.Serialize([]byte{cfg.SlaveID, c.FunctionCode, 0}); e == nil || out != nil {
						t.Fatal("accepted missing data")
					}
					for _, raw := range f.Invalid {
						pdu := makeResponse(cfg.SlaveID, c.FunctionCode, f, raw)
						req := modbus.NewTCPCommand(cfg.SlaveID, c.FunctionCode, c.StartingAddress, c.Quantity, typ)
						wire := make([]byte, 6)
						binary.BigEndian.PutUint16(wire[:2], req.RequestTransactionID)
						binary.BigEndian.PutUint16(wire[4:6], uint16(len(pdu)))
						wire = append(wire, pdu...)
						parsed, pe := req.ParseTCPResponse(wire)
						if pe != nil {
							t.Fatal(pe)
						}
						if _, e := req.ParseTCPResponse(wire[:len(wire)-1]); e == nil {
							t.Fatal("accepted truncated MBAP")
						}
						out, e := c.Serialize(parsed)
						if e == nil || out != nil {
							t.Fatalf("%s/%s accepted invalid sentinel %v (%+v %v)", p.Name, f.Key, raw, out, e)
						}
					}
					if out, e := c.Serialize([]byte{cfg.SlaveID, c.FunctionCode | 0x80, 2, 0}); e == nil || out != nil {
						t.Fatalf("%s/%s accepted exception", p.Name, f.Key)
					}
				}
			}
			t.Logf("%d profiles, %d field configurations: parser, request, positive/signed/zero, sentinel and exception checks passed", len(d.Profiles), pointCount)
		})
	}
}

// Diagnostic for pinned stock driver only. A passing diagnostic means the known
// limitation was reproduced, not that malformed response/write isolation is safe.
func TestTP819StockDecoderLimit(t *testing.T) {
	cfg := &CommandRaw{FunctionCode: 3, Quantity: 1, Endianess: "BIG", DataType: "int16", DataIdetifierListStr: "temperature"}
	req := modbus.NewTCPCommand(1, 3, 15, 1, modbus.BigEndian)
	wire := []byte{0, 0, 0, 0, 0, 4, 1, 3, 1, 0}
	binary.BigEndian.PutUint16(wire[:2], req.RequestTransactionID)
	pdu, e := req.ParseTCPResponse(wire)
	if e != nil {
		t.Fatalf("unexpected parser behavior: %v", e)
	}
	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		_, _ = cfg.Serialize(pdu)
	}()
	if !panicked {
		t.Log("stock decoder behavior changed; reassess issue")
		return
	}
	t.Log("KNOWN LIMITATION: self-consistent short PDU passes stock MBAP parser and decoder panics; require gateway validation before deployment")
	fn, _, _, e := cfg.GetWriteCommand("temperature", 1.0, 0)
	if e != nil || fn != 6 {
		t.Fatal("pinned write derivation changed")
	}
	coil := &CommandRaw{FunctionCode: 2, Quantity: 1, Endianess: "BIG", DataType: "coil", DataIdetifierListStr: "di"}
	fn, _, _, e = coil.GetWriteCommand("di", 1.0, 0)
	if e != nil || fn != 5 {
		t.Fatal("pinned write derivation changed")
	}
	t.Log("KNOWN LIMITATION: FC03 and FC02 read commands can derive FC06/FC05 writes via stock command API; prohibit at transport and tenant policy")
}

func TestTP819SiemensGroupedRead(t *testing.T) {
 b,e:=os.ReadFile(filepath.Join(os.Getenv("TP819_TEMPLATE_DIR"),"T153-siemens-7kt1665.json"));if e!=nil{t.Fatal(e)};var d templateData;if e=json.Unmarshal(b,&d);e!=nil{t.Fatal(e)}
 for _,p:=range d.Profiles {t.Run(p.Name,func(t *testing.T){
  c,e:=NewSubDeviceFormConfig(p.Config.ProtocolConfig,"1");if e!=nil||len(c.CommandRawList)!=3{t.Fatal(c,e)}
  for j,f:=range p.Fields[:2]{cmd:=c.CommandRawList[j];if cmd.FunctionCode!=4||cmd.StartingAddress!=f.Register||cmd.Quantity!=2{t.Fatal("individual request mismatch",cmd)};v,e:=cmd.Serialize(makeResponse(1,4,f,123456));if e!=nil||math.Abs(v[f.Key].(float64)-123456*f.Scale)>1e-7{t.Fatal(v,e)}}
  cmd:=c.CommandRawList[2];if cmd.FunctionCode!=4||cmd.StartingAddress!=1||cmd.Quantity!=12||cmd.DataType!="uint32"{t.Fatal("group mismatch",cmd)}
  req:=modbus.NewRTUCommand(1,4,cmd.StartingAddress,cmd.Quantity,modbus.BigEndian);q,e:=req.Serialize();if e!=nil||len(q)!=8||binary.BigEndian.Uint16(q[2:4])!=1||binary.BigEndian.Uint16(q[4:6])!=12{t.Fatal(q,e)}
  for _,raw:=range [][]uint32{{23001,23102,23203,10004,20005,30006},{0,0,0,0,0,0}}{pdu:=[]byte{1,4,24};for _,v:=range raw{var bb [4]byte;binary.BigEndian.PutUint32(bb[:],v);pdu=append(pdu,bb[:]...)};v,e:=cmd.Serialize(pdu);if e!=nil||len(v)!=6{t.Fatal(v,e)};for i,f:=range p.Fields[2:]{if math.Abs(v[f.Key].(float64)-float64(raw[i])*f.Scale)>1e-9{t.Fatal(f.Key,v)}}}
 })}
}
