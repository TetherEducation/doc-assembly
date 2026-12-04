package contentvalidator

import (
	"testing"

	"github.com/TetherEducation/doc-assembly/core/internal/core/entity"
	"github.com/TetherEducation/doc-assembly/core/internal/core/entity/portabledoc"
	"github.com/TetherEducation/doc-assembly/core/internal/core/port"
)

// tableInConditionalDoc has a tableInjector nested in a conditional and a
// variableIds list that leaves the table out, the way editors before the
// tableInjector fix saved it.
func tableInConditionalDoc(tableVariableID string) *portabledoc.Document {
	return &portabledoc.Document{
		VariableIDs: []string{"has_rows"},
		Content: &portabledoc.ProseMirrorDoc{
			Type: "doc",
			Content: []portabledoc.Node{
				{
					Type: portabledoc.NodeTypeConditional,
					Attrs: map[string]any{
						"conditions": map[string]any{
							"id":    "group-1",
							"type":  "group",
							"logic": "AND",
							"children": []any{
								map[string]any{
									"id":         "rule-1",
									"type":       "rule",
									"variableId": "has_rows",
									"operator":   "is_true",
									"value":      map[string]any{"mode": "text", "value": ""},
								},
							},
						},
					},
					Content: []portabledoc.Node{
						{
							Type:  portabledoc.NodeTypeTableInjector,
							Attrs: map[string]any{"variableId": tableVariableID, "label": "Rows", "lang": "es"},
						},
					},
				},
			},
		},
	}
}

func TestExtractInjectables_IncludesTableRefsMissingFromVariableIDs(t *testing.T) {
	vctx := &validationContext{
		versionID: "version-1",
		doc:       tableInConditionalDoc("rows_table"),
		accessibleInjectableList: []*entity.InjectableDefinition{
			{ID: "has_rows", Key: "has_rows", SourceType: entity.InjectableSourceTypeExternal},
			{ID: "rows_table", Key: "rows_table", SourceType: entity.InjectableSourceTypeExternal},
		},
	}

	got := extractInjectables(vctx)

	keys := map[string]bool{}
	for _, injectable := range got {
		keys[injectable.GetKey()] = true
	}
	if len(got) != 2 || !keys["has_rows"] || !keys["rows_table"] {
		t.Fatalf("expected has_rows and rows_table, got %v", keys)
	}
}

func TestExtractInjectables_TableRefCountedOnceWhenAlsoInVariableIDs(t *testing.T) {
	doc := tableInConditionalDoc("rows_table")
	doc.VariableIDs = append(doc.VariableIDs, "rows_table")
	vctx := &validationContext{
		versionID: "version-1",
		doc:       doc,
		accessibleInjectableList: []*entity.InjectableDefinition{
			{ID: "has_rows", Key: "has_rows", SourceType: entity.InjectableSourceTypeExternal},
			{ID: "rows_table", Key: "rows_table", SourceType: entity.InjectableSourceTypeExternal},
		},
	}

	if got := extractInjectables(vctx); len(got) != 2 {
		t.Fatalf("expected 2 extracted injectables, got %d", len(got))
	}
}

func TestValidateVariables_TableRefNeedsAccessNotVariableIDs(t *testing.T) {
	cases := []struct {
		name       string
		tableVarID string
		accessible []string
		wantCodes  []string
	}{
		{
			name:       "accessible table missing from variableIds is valid",
			tableVarID: "rows_table",
			accessible: []string{"has_rows", "rows_table"},
		},
		{
			name:       "inaccessible table is flagged",
			tableVarID: "other_table",
			accessible: []string{"has_rows", "rows_table"},
			wantCodes:  []string{ErrCodeInaccessibleVariable},
		},
		{
			name:       "table without a variable is flagged",
			tableVarID: "",
			accessible: []string{"has_rows"},
			wantCodes:  []string{ErrCodeUnknownVariable},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := port.NewValidationResult()
			doc := tableInConditionalDoc(tc.tableVarID)
			vctx := &validationContext{
				doc:                   doc,
				result:                result,
				variableSet:           portabledoc.NewSet(doc.VariableIDs),
				accessibleInjectables: portabledoc.NewSet(tc.accessible),
			}

			(&Service{}).validateVariables(vctx)

			if result.ErrorCount() != len(tc.wantCodes) {
				t.Fatalf("expected %d errors, got %#v", len(tc.wantCodes), result.Errors)
			}
			for i, code := range tc.wantCodes {
				if result.Errors[i].Code != code {
					t.Fatalf("error %d: expected code %s, got %#v", i, code, result.Errors[i])
				}
				if result.Errors[i].Path != "content.tableInjector[0].attrs.variableId" {
					t.Fatalf("error %d: unexpected path %q", i, result.Errors[i].Path)
				}
			}
		})
	}
}
