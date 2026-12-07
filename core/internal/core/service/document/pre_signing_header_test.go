package document

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/TetherEducation/doc-assembly/core/internal/core/entity"
	"github.com/TetherEducation/doc-assembly/core/internal/core/entity/portabledoc"
	"github.com/TetherEducation/doc-assembly/core/internal/core/port"
	documentuc "github.com/TetherEducation/doc-assembly/core/internal/core/usecase/document"
)

// pngBytes is the PNG signature followed by padding; enough for content sniffing.
var pngBytes = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 16)...)

type headerStorage struct {
	port.StorageAdapter
	requests []*port.StorageRequest
	data     []byte
	err      error
}

func (s *headerStorage) Download(_ context.Context, req *port.StorageRequest) ([]byte, error) {
	s.requests = append(s.requests, req)
	return s.data, s.err
}

func intPtr(v int) *int { return &v }

func TestResolvePreviewHeader_NilOrDisabled(t *testing.T) {
	svc := &PreSigningService{}
	assert.Nil(t, svc.resolvePreviewHeader(context.Background(), nil, nil, nil))
	assert.Nil(t, svc.resolvePreviewHeader(context.Background(), &portabledoc.DocumentHeader{
		Enabled:  false,
		ImageURL: ptrString("https://cdn.example.com/logo.png"),
	}, nil, nil))
}

func TestResolvePreviewHeader_StaticURL(t *testing.T) {
	svc := &PreSigningService{}
	got := svc.resolvePreviewHeader(context.Background(), &portabledoc.DocumentHeader{
		Enabled:     true,
		Layout:      portabledoc.HeaderLayoutImageRight,
		ImageURL:    ptrString("https://cdn.example.com/logo.png"),
		ImageAlt:    "Logo",
		ImageWidth:  intPtr(120),
		ImageHeight: intPtr(60),
	}, nil, nil)

	require.NotNil(t, got)
	assert.Equal(t, portabledoc.HeaderLayoutImageRight, got.Layout)
	assert.Equal(t, "https://cdn.example.com/logo.png", got.ImageURL)
	assert.Equal(t, "Logo", got.ImageAlt)
	assert.Equal(t, 120, *got.ImageWidth)
	assert.Equal(t, 60, *got.ImageHeight)
	assert.Nil(t, got.Content)
}

func TestResolvePreviewHeader_InjectableFromSnapshotOverridesStaticURL(t *testing.T) {
	svc := &PreSigningService{}
	header := &portabledoc.DocumentHeader{
		Enabled:           true,
		Layout:            "unknown-layout",
		ImageURL:          ptrString("https://cdn.example.com/fallback.png"),
		ImageInjectableID: ptrString("campus_logo"),
	}

	got := svc.resolvePreviewHeader(context.Background(), header, map[string]any{
		"campus_logo": "https://atrio.example.com/signed/logo.png",
	}, nil)

	require.NotNil(t, got)
	assert.Equal(t, portabledoc.HeaderLayoutImageLeft, got.Layout, "unknown layouts fall back to image-left")
	assert.Equal(t, "https://atrio.example.com/signed/logo.png", got.ImageURL)
}

func TestResolvePreviewHeader_InjectableMissingFallsBackToStaticURL(t *testing.T) {
	svc := &PreSigningService{}
	got := svc.resolvePreviewHeader(context.Background(), &portabledoc.DocumentHeader{
		Enabled:           true,
		ImageURL:          ptrString("https://cdn.example.com/fallback.png"),
		ImageInjectableID: ptrString("campus_logo"),
	}, map[string]any{}, nil)

	require.NotNil(t, got)
	assert.Equal(t, "https://cdn.example.com/fallback.png", got.ImageURL)
}

func TestResolvePreviewHeader_EmptyInjectableValueMeansNoImage(t *testing.T) {
	svc := &PreSigningService{}
	for name, value := range map[string]any{"empty": "", "null": nil} {
		t.Run(name, func(t *testing.T) {
			got := svc.resolvePreviewHeader(context.Background(), &portabledoc.DocumentHeader{
				Enabled:           true,
				ImageURL:          ptrString("https://cdn.example.com/fallback.png"),
				ImageInjectableID: ptrString("campus_logo"),
				ImageWidth:        intPtr(100),
			}, map[string]any{"campus_logo": value}, nil)

			require.NotNil(t, got)
			assert.Empty(t, got.ImageURL)
			assert.Nil(t, got.ImageWidth)
		})
	}
}

func TestResolvePreviewHeader_StorageImageResolvesToDataURL(t *testing.T) {
	storage := &headerStorage{data: pngBytes}
	svc := &PreSigningService{storageAdapter: storage}

	got := svc.resolvePreviewHeader(context.Background(), &portabledoc.DocumentHeader{
		Enabled:  true,
		ImageURL: ptrString("storage://gallery/tenant/logo.png"),
	}, nil, nil)

	require.NotNil(t, got)
	assert.Equal(t, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(pngBytes), got.ImageURL)
	require.Len(t, storage.requests, 1)
	assert.Equal(t, "gallery/tenant/logo.png", storage.requests[0].Key)
	assert.Equal(t, entity.EnvironmentProd, storage.requests[0].Environment)
}

func TestResolvePreviewHeader_StorageFailureOmitsImage(t *testing.T) {
	cases := map[string]*PreSigningService{
		"download error": {storageAdapter: &headerStorage{err: errors.New("not found")}},
		"no adapter":     {},
	}
	for name, svc := range cases {
		t.Run(name, func(t *testing.T) {
			got := svc.resolvePreviewHeader(context.Background(), &portabledoc.DocumentHeader{
				Enabled:           true,
				ImageInjectableID: ptrString("campus_logo"),
				ImageAlt:          "Logo",
			}, map[string]any{"campus_logo": "storage://gallery/missing.png"}, nil)

			require.NotNil(t, got)
			assert.Empty(t, got.ImageURL, "storage:// must never reach the browser")
			assert.Empty(t, got.ImageAlt)
		})
	}
}

func TestResolvePreviewHeader_UnsupportedSchemeOmitsImage(t *testing.T) {
	svc := &PreSigningService{}
	got := svc.resolvePreviewHeader(context.Background(), &portabledoc.DocumentHeader{
		Enabled:  true,
		ImageURL: ptrString("javascript:alert(1)"),
	}, nil, nil)

	require.NotNil(t, got)
	assert.Empty(t, got.ImageURL)
}

func TestResolvePreviewHeader_ResolvesTextInjectors(t *testing.T) {
	svc := &PreSigningService{}
	got := svc.resolvePreviewHeader(context.Background(), &portabledoc.DocumentHeader{
		Enabled: true,
		Content: &portabledoc.ProseMirrorDoc{
			Type: "doc",
			Content: []portabledoc.Node{{
				Type: portabledoc.NodeTypeParagraph,
				Content: []portabledoc.Node{
					{Type: portabledoc.NodeTypeText, Text: ptrString("Colegio: ")},
					{Type: portabledoc.NodeTypeInjector, Attrs: map[string]any{
						"type":       portabledoc.InjectorTypeText,
						"variableId": "campus_name",
					}},
					{Type: portabledoc.NodeTypeText, Text: ptrString(" — ")},
					{Type: portabledoc.NodeTypeInjector, Attrs: map[string]any{
						"type":           portabledoc.InjectorTypeRoleText,
						"isRoleVariable": true,
						"roleId":         "role-guardian",
						"propertyKey":    portabledoc.RolePropertyName,
					}},
				},
			}},
		},
	}, map[string]any{"campus_name": "Colegio Del Pino"}, map[string]port.SignerRoleValue{
		"role-guardian": {Name: "Ana Pérez"},
	})

	require.NotNil(t, got)
	require.NotNil(t, got.Content)
	var doc portabledoc.ProseMirrorDoc
	require.NoError(t, json.Unmarshal(got.Content, &doc))
	require.Len(t, doc.Content, 1)
	var text string
	for _, node := range doc.Content[0].Content {
		require.Equal(t, portabledoc.NodeTypeText, node.Type)
		text += *node.Text
	}
	assert.Equal(t, "Colegio: Colegio Del Pino — Ana Pérez", text)
}

// The pre-signing form response carries the resolved header end to end.
func TestPreSigningForm_IncludesResolvedHeader(t *testing.T) {
	var content map[string]any
	require.NoError(t, json.Unmarshal(answersContent(answersField("q1", answersGuardianRole, true)), &content))
	content["header"] = map[string]any{
		"enabled":           true,
		"layout":            "image-center",
		"imageUrl":          "https://cdn.example.com/fallback.png",
		"imageInjectableId": "campus_logo",
		"imageHeight":       48,
	}
	raw, err := json.Marshal(content)
	require.NoError(t, err)

	env := newAnswersEnv(raw, entity.TokenTypePreSigning)
	env.svc.documentRepo.(*answersDocumentRepo).doc.InjectedValuesSnapshot =
		json.RawMessage(`{"campus_logo":"https://atrio.example.com/signed/logo.png"}`)

	page, err := env.svc.GetPublicSigningPage(context.Background(), "token-guardian")
	require.NoError(t, err)
	require.Equal(t, documentuc.StepPreview, page.Step)
	require.NotNil(t, page.Form)
	require.NotNil(t, page.Form.Header)
	assert.Equal(t, portabledoc.HeaderLayoutImageCenter, page.Form.Header.Layout)
	assert.Equal(t, "https://atrio.example.com/signed/logo.png", page.Form.Header.ImageURL)
	assert.Equal(t, 48, *page.Form.Header.ImageHeight)
}

func TestPreSigningForm_OmitsHeaderWhenTemplateHasNone(t *testing.T) {
	env := newAnswersEnv(answersContent(answersField("q1", answersGuardianRole, true)), entity.TokenTypePreSigning)

	page, err := env.svc.GetPublicSigningPage(context.Background(), "token-guardian")
	require.NoError(t, err)
	require.NotNil(t, page.Form)
	assert.Nil(t, page.Form.Header)
}
