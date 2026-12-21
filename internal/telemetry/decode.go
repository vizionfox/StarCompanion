// Package telemetry reads Star Citizen's official local telemetry service.
package telemetry

import (
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
)

// schema.json is generated from CIG's .proto files by tools/gen_schema.py.
//
//go:embed schema.json
var schemaJSON []byte

type field struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Ref      string `json:"ref"`
	Repeated bool   `json:"repeated"`
	Optional bool   `json:"optional"`
}

var schema struct {
	Messages map[string]map[string]field  `json:"messages"`
	Enums    map[string]map[string]string `json:"enums"`
}

const pkg = "sc.game.telemetry.v1."

func init() {
	if err := json.Unmarshal(schemaJSON, &schema); err != nil {
		panic(err)
	}
}

// Msg is a decoded protobuf message. Fields that the game left out are absent
// when the schema marks them optional, and hold their zero value otherwise.
type Msg map[string]any

// Decode decodes one TelemetryStreamResponse.
func Decode(b []byte) (Msg, error) { return decode(pkg+"TelemetryStreamResponse", b, 0) }

var errShort = errors.New("telemetry frame is cut short")

func decode(name string, b []byte, depth int) (Msg, error) {
	if depth > 32 {
		return nil, errors.New("telemetry frame is nested too deeply")
	}
	fields, ok := schema.Messages[name]
	if !ok {
		return nil, fmt.Errorf("unknown message %s", name)
	}
	out := Msg{}
	for _, f := range fields {
		if f.Repeated {
			out[f.Name] = []any{}
		} else if !f.Optional && f.Type != "message" {
			out[f.Name] = zero(f)
		}
	}
	for len(b) > 0 {
		tag, n := binary.Uvarint(b)
		if n <= 0 {
			return nil, errShort
		}
		b = b[n:]
		wire := int(tag & 7)
		var raw uint64
		var data []byte
		switch wire {
		case 0:
			if raw, n = binary.Uvarint(b); n <= 0 {
				return nil, errShort
			}
			b = b[n:]
		case 1:
			if len(b) < 8 {
				return nil, errShort
			}
			raw, b = binary.LittleEndian.Uint64(b), b[8:]
		case 5:
			if len(b) < 4 {
				return nil, errShort
			}
			raw, b = uint64(binary.LittleEndian.Uint32(b)), b[4:]
		case 2:
			l, n := binary.Uvarint(b)
			if n <= 0 || l > uint64(len(b)-n) {
				return nil, errShort
			}
			data, b = b[n:n+int(l)], b[n+int(l):]
		default:
			return nil, fmt.Errorf("unsupported wire type %d", wire)
		}
		f, known := fields[strconv.FormatUint(tag>>3, 10)]
		if !known {
			continue // a field from a newer game patch
		}
		switch f.Type {
		case "message", "string", "bytes":
			if wire != 2 {
				return nil, fmt.Errorf("field %s has the wrong type", f.Name)
			}
			var v any = string(data)
			if f.Type == "message" {
				m, err := decode(f.Ref, data, depth+1)
				if err != nil {
					return nil, err
				}
				v = m
			}
			set(out, f, v)
		default:
			if wire != 2 {
				if wire != wireOf(f.Type) {
					return nil, fmt.Errorf("field %s has the wrong type", f.Name)
				}
				set(out, f, scalar(f, raw))
				continue
			}
			// Packed repeated scalars.
			for len(data) > 0 {
				var v uint64
				n := 0
				switch wireOf(f.Type) {
				case 5:
					if len(data) >= 4 {
						v, n = uint64(binary.LittleEndian.Uint32(data)), 4
					}
				case 1:
					if len(data) >= 8 {
						v, n = binary.LittleEndian.Uint64(data), 8
					}
				default:
					v, n = binary.Uvarint(data)
				}
				if n <= 0 {
					return nil, errShort
				}
				data = data[n:]
				set(out, f, scalar(f, v))
			}
		}
	}
	return out, nil
}

func set(m Msg, f field, v any) {
	if f.Repeated {
		m[f.Name] = append(m[f.Name].([]any), v)
		return
	}
	m[f.Name] = v
}

func wireOf(t string) int {
	switch t {
	case "float", "fixed32", "sfixed32":
		return 5
	case "double", "fixed64", "sfixed64":
		return 1
	}
	return 0
}

func zero(f field) any {
	if f.Type == "string" || f.Type == "bytes" {
		return ""
	}
	return scalar(f, 0)
}

// scalar returns bool, string (enums) or float64. NaN and infinity become 0,
// because JSON can't carry them.
func scalar(f field, raw uint64) any {
	switch f.Type {
	case "bool":
		return raw != 0
	case "enum":
		if s, ok := schema.Enums[f.Ref][strconv.FormatInt(int64(raw), 10)]; ok {
			return s
		}
		return "unknown"
	case "float":
		return finite(float64(math.Float32frombits(uint32(raw))))
	case "double":
		return finite(math.Float64frombits(raw))
	case "uint32", "uint64", "fixed32", "fixed64":
		return float64(raw)
	case "int32":
		return float64(int32(raw))
	case "sint32", "sint64":
		return float64(int64(raw>>1) ^ -int64(raw&1))
	case "sfixed32":
		return float64(int32(raw))
	}
	return float64(int64(raw))
}

func finite(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

// Msg returns the sub-message at path, or nil.
func (m Msg) Msg(path ...string) Msg {
	for _, p := range path {
		if m == nil {
			return nil
		}
		m, _ = m[p].(Msg)
	}
	return m
}

// Str returns the string or enum in field, or "".
func (m Msg) Str(field string) string { s, _ := m[field].(string); return s }

// Num returns the number in field and whether it is present.
func (m Msg) Num(field string) (float64, bool) { v, ok := m[field].(float64); return v, ok }

// Bool returns the flag in field.
func (m Msg) Bool(field string) bool { v, _ := m[field].(bool); return v }

// List returns the messages in a repeated field.
func (m Msg) List(field string) []Msg {
	raw, _ := m[field].([]any)
	var out []Msg
	for _, r := range raw {
		if v, ok := r.(Msg); ok {
			out = append(out, v)
		}
	}
	return out
}
