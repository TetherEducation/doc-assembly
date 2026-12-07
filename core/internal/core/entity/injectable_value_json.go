package entity

import (
	"encoding/json"
	"fmt"
	"time"
)

// JSON type names of an InjectableValue. They match what the Typst
// converter reads back from a stored snapshot (parseInjectableValue) and what
// the editor sends as a table cell value (TableCellValue in the app).
const (
	injectableJSONTypeString = "STRING"
	injectableJSONTypeNumber = "NUMBER"
	injectableJSONTypeBool   = "BOOLEAN"
	injectableJSONTypeDate   = "DATE"
	injectableJSONTypeTable  = "TABLE"
	injectableJSONTypeImage  = "IMAGE"
	injectableJSONTypeList   = "LIST"
)

// injectableTimeLayouts are accepted when reading a DATE value. The first is
// the one written; the others match what the Typst converter accepts.
var injectableTimeLayouts = []string{time.RFC3339Nano, "2006-01-02", "2006-01-02T15:04:05"}

// injectableValueJSON is the wire form of an InjectableValue, e.g.
// {"type":"STRING","strVal":"Ana"} or {"type":"DATE","timeVal":"2026-03-15T00:00:00Z"}.
type injectableValueJSON struct {
	Type     string      `json:"type"`
	StrVal   *string     `json:"strVal,omitempty"`
	NumVal   *float64    `json:"numVal,omitempty"`
	BoolVal  *bool       `json:"boolVal,omitempty"`
	TimeVal  *string     `json:"timeVal,omitempty"`
	TableVal *TableValue `json:"tableVal,omitempty"`
	ListVal  *ListValue  `json:"listVal,omitempty"`
}

// MarshalJSON encodes the value with its type, so that nested values (table
// cells, list items) survive being stored in a document's injected values snapshot.
func (v InjectableValue) MarshalJSON() ([]byte, error) {
	var out injectableValueJSON
	switch v.typ {
	case ValueTypeString:
		out = injectableValueJSON{Type: injectableJSONTypeString, StrVal: &v.strVal}
	case ValueTypeNumber:
		out = injectableValueJSON{Type: injectableJSONTypeNumber, NumVal: &v.numVal}
	case ValueTypeBool:
		out = injectableValueJSON{Type: injectableJSONTypeBool, BoolVal: &v.boolVal}
	case ValueTypeTime:
		ts := v.timeVal.Format(time.RFC3339Nano)
		out = injectableValueJSON{Type: injectableJSONTypeDate, TimeVal: &ts}
	case ValueTypeTable:
		out = injectableValueJSON{Type: injectableJSONTypeTable, TableVal: v.tableVal}
	case ValueTypeImage:
		out = injectableValueJSON{Type: injectableJSONTypeImage, StrVal: &v.strVal}
	case ValueTypeList:
		out = injectableValueJSON{Type: injectableJSONTypeList, ListVal: v.listVal}
	default:
		return nil, fmt.Errorf("marshal injectable value: unknown value type %d", v.typ)
	}
	return json.Marshal(out)
}

// UnmarshalJSON decodes the form written by MarshalJSON. An object without a
// type (snapshots written before values had a JSON form stored cells as {})
// decodes to the zero value, which renders as an empty cell.
func (v *InjectableValue) UnmarshalJSON(data []byte) error {
	var in injectableValueJSON
	if err := json.Unmarshal(data, &in); err != nil {
		return fmt.Errorf("unmarshal injectable value: %w", err)
	}

	switch in.Type {
	case "":
		*v = InjectableValue{}
	case injectableJSONTypeString:
		*v = StringValue(deref(in.StrVal))
	case injectableJSONTypeNumber:
		*v = NumberValue(deref(in.NumVal))
	case injectableJSONTypeBool:
		*v = BoolValue(deref(in.BoolVal))
	case injectableJSONTypeDate:
		t, err := parseInjectableTime(deref(in.TimeVal))
		if err != nil {
			return err
		}
		*v = TimeValue(t)
	case injectableJSONTypeTable:
		*v = TableValueData(in.TableVal)
	case injectableJSONTypeImage:
		*v = ImageValue(deref(in.StrVal))
	case injectableJSONTypeList:
		*v = ListValueData(in.ListVal)
	default:
		return fmt.Errorf("unmarshal injectable value: unknown type %q", in.Type)
	}
	return nil
}

func parseInjectableTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	for _, layout := range injectableTimeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unmarshal injectable value: invalid timeVal %q", s)
}

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}
