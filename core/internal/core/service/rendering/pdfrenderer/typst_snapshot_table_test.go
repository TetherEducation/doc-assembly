package pdfrenderer

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/TetherEducation/doc-assembly/core/internal/core/entity"
	"github.com/TetherEducation/doc-assembly/core/internal/core/entity/portabledoc"
)

// injectablesFromSnapshot reads a snapshot the way the render paths do
// (executor, pre-signing and read-only view services).
func injectablesFromSnapshot(t *testing.T, snapshot json.RawMessage) map[string]any {
	t.Helper()
	var injectables map[string]any
	require.NoError(t, json.Unmarshal(snapshot, &injectables))
	return injectables
}

func renderTableInjector(injectables map[string]any, variableID string) string {
	c := newTestConverter(injectables, nil)
	return c.convertNode(portabledoc.Node{
		Type:  portabledoc.NodeTypeTableInjector,
		Attrs: map[string]any{"variableId": variableID, "lang": "es"},
	})
}

func TestTableInjector_RendersCellsFromInjectedValuesSnapshot(t *testing.T) {
	table := entity.NewTableValue()
	table.AddColumn("name", map[string]string{"es": "Nombre"}, entity.ValueTypeString)
	table.AddColumn("amount", map[string]string{"es": "Monto"}, entity.ValueTypeNumber)
	table.AddColumn("active", map[string]string{"es": "Activo"}, entity.ValueTypeBool)
	table.AddColumn("since", map[string]string{"es": "Desde"}, entity.ValueTypeTime)
	table.AddRow(
		entity.Cell(entity.StringValue("Ana Pérez")),
		entity.Cell(entity.NumberValue(1500)),
		entity.Cell(entity.BoolValue(true)),
		entity.Cell(entity.TimeValue(time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC))),
	)

	// Same shape the document generator builds: top-level values via AsAny().
	resolved := map[string]any{
		"student_table": entity.TableValueData(table).AsAny(),
		"student_name":  entity.StringValue("Ana").AsAny(),
	}
	doc := &entity.Document{}
	require.NoError(t, doc.SetInjectedValuesSnapshot(resolved))

	injectables := injectablesFromSnapshot(t, doc.InjectedValuesSnapshot)
	assert.Equal(t, "Ana", injectables["student_name"], "scalar top-level values stay plain")

	got := renderTableInjector(injectables, "student_table")
	for _, want := range []string{"Nombre", "Ana Pérez", "1500", "Yes", "2026-03-15"} {
		assert.True(t, strings.Contains(got, want), "expected %q in rendered table, got %q", want, got)
	}
}

func TestTableInjector_LegacySnapshotWithEmptyCellsRendersEmpty(t *testing.T) {
	snapshot := json.RawMessage(`{"t":{"columns":[{"key":"name","labels":{"es":"Nombre"},"dataType":0}],` +
		`"rows":[{"cells":[{"value":{}}]}]}}`)

	got := renderTableInjector(injectablesFromSnapshot(t, snapshot), "t")
	assert.Contains(t, got, "Nombre")
	assert.Contains(t, got, "#table(")
}

func TestListInjector_RendersItemsFromInjectedValuesSnapshot(t *testing.T) {
	list := entity.NewListValue()
	list.AddItem(entity.StringValue("Matrícula pagada"))
	list.AddItem(entity.NumberValue(42))

	doc := &entity.Document{}
	require.NoError(t, doc.SetInjectedValuesSnapshot(map[string]any{"docs": entity.ListValueData(list).AsAny()}))

	c := newTestConverter(injectablesFromSnapshot(t, doc.InjectedValuesSnapshot), nil)
	got := c.convertNode(portabledoc.Node{
		Type:  portabledoc.NodeTypeListInjector,
		Attrs: map[string]any{"variableId": "docs", "lang": "es"},
	})
	assert.Contains(t, got, "Matrícula pagada")
	assert.Contains(t, got, "42")
}
