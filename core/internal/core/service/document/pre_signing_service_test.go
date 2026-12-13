package document

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/TetherEducation/doc-assembly/core/internal/core/entity"
	"github.com/TetherEducation/doc-assembly/core/internal/core/entity/portabledoc"
	"github.com/TetherEducation/doc-assembly/core/internal/core/port"
)

func TestResolvePreviewNodes_ReplacesInjectorsWithResolvedText(t *testing.T) {
	nodes := []portabledoc.Node{
		{
			Type: portabledoc.NodeTypeParagraph,
			Content: []portabledoc.Node{
				{Type: portabledoc.NodeTypeText, Text: ptrString("Nombre: ")},
				{
					Type: portabledoc.NodeTypeInjector,
					Attrs: map[string]any{
						"type":       portabledoc.InjectorTypeText,
						"variableId": "student_name",
					},
				},
			},
		},
	}

	got := resolvePreviewNodes(nodes, map[string]any{
		"student_name": "Juan Perez",
	}, nil)

	require.Len(t, got, 1)
	require.Len(t, got[0].Content, 2)
	assert.Equal(t, portabledoc.NodeTypeText, got[0].Content[0].Type)
	assert.Equal(t, "Nombre: ", *got[0].Content[0].Text)
	assert.Equal(t, portabledoc.NodeTypeText, got[0].Content[1].Type)
	require.NotNil(t, got[0].Content[1].Text)
	assert.Equal(t, "Juan Perez", *got[0].Content[1].Text)
}

func TestResolvePreviewNodes_ResolvesRoleVariable(t *testing.T) {
	nodes := []portabledoc.Node{
		{
			Type: portabledoc.NodeTypeParagraph,
			Content: []portabledoc.Node{
				{
					Type: portabledoc.NodeTypeInjector,
					Attrs: map[string]any{
						"type":           portabledoc.InjectorTypeRoleText,
						"isRoleVariable": true,
						"roleId":         "role-guardian",
						"propertyKey":    portabledoc.RolePropertyEmail,
						"prefix":         "<",
						"suffix":         ">",
					},
				},
			},
		},
	}

	got := resolvePreviewNodes(nodes, nil, map[string]port.SignerRoleValue{
		"role-guardian": {
			Name:  "Apoderado",
			Email: "guardian@example.com",
		},
	})

	require.Len(t, got, 1)
	require.Len(t, got[0].Content, 1)
	assert.Equal(t, portabledoc.NodeTypeText, got[0].Content[0].Type)
	require.NotNil(t, got[0].Content[0].Text)
	assert.Equal(t, "<guardian@example.com>", *got[0].Content[0].Text)
}

func ptrString(v string) *string {
	return &v
}

func TestShouldRequestProviderStatusRefresh(t *testing.T) {
	base := time.Date(2026, 5, 6, 12, 0, 0, 0, time.UTC)
	providerID := "provider-doc-1"
	tests := []struct {
		name    string
		attempt *entity.SigningAttempt
		want    bool
	}{
		{
			name: "requests refresh for stale signing-ready attempt",
			attempt: &entity.SigningAttempt{
				Status:             entity.SigningAttemptStatusSigningReady,
				ProviderDocumentID: &providerID,
				UpdatedAt:          ptrTime(base.Add(-publicSigningStatusRefreshInterval - time.Second)),
			},
			want: true,
		},
		{
			name: "does not refresh before interval elapses",
			attempt: &entity.SigningAttempt{
				Status:             entity.SigningAttemptStatusSigningReady,
				ProviderDocumentID: &providerID,
				UpdatedAt:          ptrTime(base.Add(-publicSigningStatusRefreshInterval + time.Second)),
			},
			want: false,
		},
		{
			name: "does not refresh attempts without provider document",
			attempt: &entity.SigningAttempt{
				Status:    entity.SigningAttemptStatusSigning,
				UpdatedAt: ptrTime(base.Add(-publicSigningStatusRefreshInterval - time.Second)),
			},
			want: false,
		},
		{
			name: "does not refresh terminal attempts",
			attempt: &entity.SigningAttempt{
				Status:             entity.SigningAttemptStatusCompleted,
				ProviderDocumentID: &providerID,
				UpdatedAt:          ptrTime(base.Add(-publicSigningStatusRefreshInterval - time.Second)),
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, shouldRequestProviderStatusRefresh(tt.attempt, base))
		})
	}
}

func ptrTime(v time.Time) *time.Time { return &v }

func TestResolvePreviewNodes_ResolvesLinkHrefVariables(t *testing.T) {
	link := func(href string) portabledoc.Mark {
		return portabledoc.Mark{Type: portabledoc.MarkTypeLink, Attrs: map[string]any{"href": href, "target": "_blank"}}
	}
	bold := portabledoc.Mark{Type: portabledoc.MarkTypeBold}
	original := "https://admision.mineduc.cl/vitrina-vue/establecimiento/{{rbd}}"
	nodes := []portabledoc.Node{
		{
			Type: portabledoc.NodeTypeParagraph,
			Content: []portabledoc.Node{
				{Type: portabledoc.NodeTypeText, Text: ptrString("ficha "), Marks: []portabledoc.Mark{bold, link(original)}},
				{
					Type:  portabledoc.NodeTypeInjector,
					Attrs: map[string]any{"type": portabledoc.InjectorTypeText, "variableId": "rbd"},
					Marks: []portabledoc.Mark{link(original)},
				},
				{Type: portabledoc.NodeTypeText, Text: ptrString(" sitio"), Marks: []portabledoc.Mark{link("{{site}}")}},
			},
		},
	}

	got := resolvePreviewNodes(nodes, map[string]any{"rbd": float64(12345), "site": "javascript:alert(1)"}, nil)

	require.Len(t, got[0].Content, 3)
	want := "https://admision.mineduc.cl/vitrina-vue/establecimiento/12345"
	require.Len(t, got[0].Content[0].Marks, 2)
	assert.Equal(t, bold, got[0].Content[0].Marks[0])
	assert.Equal(t, want, got[0].Content[0].Marks[1].Attrs["href"])
	assert.Equal(t, "_blank", got[0].Content[0].Marks[1].Attrs["target"])
	assert.Equal(t, want, got[0].Content[1].Marks[0].Attrs["href"])
	assert.Empty(t, got[0].Content[2].Marks, "unsafe resolved link is dropped")
	assert.Equal(t, original, nodes[0].Content[0].Marks[1].Attrs["href"], "input marks are not mutated")
}
