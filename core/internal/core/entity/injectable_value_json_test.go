package entity

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInjectableValue_MarshalJSON_Shape(t *testing.T) {
	date := time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name  string
		value InjectableValue
		want  string
	}{
		{"string", StringValue("Hola"), `{"type":"STRING","strVal":"Hola"}`},
		{"empty string", StringValue(""), `{"type":"STRING","strVal":""}`},
		{"number", NumberValue(1500.5), `{"type":"NUMBER","numVal":1500.5}`},
		{"zero number", NumberValue(0), `{"type":"NUMBER","numVal":0}`},
		{"bool true", BoolValue(true), `{"type":"BOOLEAN","boolVal":true}`},
		{"bool false", BoolValue(false), `{"type":"BOOLEAN","boolVal":false}`},
		{"date", TimeValue(date), `{"type":"DATE","timeVal":"2026-03-15T00:00:00Z"}`},
		{"image", ImageValue("https://x/y.png"), `{"type":"IMAGE","strVal":"https://x/y.png"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(tt.value)
			require.NoError(t, err)
			assert.JSONEq(t, tt.want, string(got))
		})
	}
}

func TestInjectableValue_JSONRoundTrip(t *testing.T) {
	date := time.Date(2026, 3, 15, 10, 30, 0, 123, time.UTC)

	inner := NewTableValue()
	inner.AddColumn("k", map[string]string{"es": "K"}, ValueTypeString)
	inner.AddRow(Cell(StringValue("nested")))

	list := NewListValue()
	list.AddItem(StringValue("one"))
	list.AddNestedItem(NumberValue(2), ListItem{Value: new(BoolValue(true))})

	values := []InjectableValue{
		StringValue("Hola"),
		NumberValue(42.25),
		BoolValue(true),
		BoolValue(false),
		TimeValue(date),
		ImageValue("https://x/y.png"),
		TableValueData(inner),
		ListValueData(list),
	}
	for _, v := range values {
		data, err := json.Marshal(v)
		require.NoError(t, err)

		var got InjectableValue
		require.NoError(t, json.Unmarshal(data, &got), "json: %s", data)
		assert.Equal(t, v.Type(), got.Type(), "json: %s", data)
		assert.Equal(t, v.AsAny(), got.AsAny(), "json: %s", data)
	}
}

func TestTableValue_JSONRoundTrip_KeepsCellValues(t *testing.T) {
	date := time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)

	table := NewTableValue()
	table.AddColumn("name", map[string]string{"es": "Nombre"}, ValueTypeString)
	table.AddColumn("amount", map[string]string{"es": "Monto"}, ValueTypeNumber)
	table.AddColumn("active", map[string]string{"es": "Activo"}, ValueTypeBool)
	table.AddColumn("since", map[string]string{"es": "Desde"}, ValueTypeTime)
	table.AddRow(
		Cell(StringValue("Ana")),
		Cell(NumberValue(1500)),
		Cell(BoolValue(true)),
		Cell(TimeValue(date)),
	)
	table.AddRow(CellWithSpan(StringValue("Total"), 3, 1), EmptyCell())

	data, err := json.Marshal(table)
	require.NoError(t, err)

	var got TableValue
	require.NoError(t, json.Unmarshal(data, &got))
	assert.Equal(t, *table, got)
}

func TestTableCell_UnmarshalJSON_LegacyEmptyValue(t *testing.T) {
	// Snapshots written before InjectableValue had a JSON encoding stored
	// every cell value as an empty object.
	var row TableRow
	require.NoError(t, json.Unmarshal([]byte(`{"cells":[{"value":{}},{"value":null},{}]}`), &row))
	require.Len(t, row.Cells, 3)

	require.NotNil(t, row.Cells[0].Value)
	assert.Equal(t, InjectableValue{}, *row.Cells[0].Value)
	assert.Nil(t, row.Cells[1].Value)
	assert.Nil(t, row.Cells[2].Value)
}

func TestInjectableValue_UnmarshalJSON_Errors(t *testing.T) {
	var v InjectableValue
	assert.Error(t, json.Unmarshal([]byte(`{"type":"WHATEVER"}`), &v))
	assert.Error(t, json.Unmarshal([]byte(`{"type":"DATE","timeVal":"not-a-date"}`), &v))
	assert.Error(t, json.Unmarshal([]byte(`"plain"`), &v))
}
