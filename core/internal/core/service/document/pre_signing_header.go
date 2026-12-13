package document

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/TetherEducation/doc-assembly/core/internal/core/entity"
	"github.com/TetherEducation/doc-assembly/core/internal/core/entity/portabledoc"
	"github.com/TetherEducation/doc-assembly/core/internal/core/port"
	documentuc "github.com/TetherEducation/doc-assembly/core/internal/core/usecase/document"
)

const (
	storageURLPrefix = "storage://"
	// maxPreviewHeaderImageBytes bounds the storage image inlined as a data URL
	// in the public signing page response.
	maxPreviewHeaderImageBytes = 5 << 20
)

// resolvePreviewHeader builds the letterhead shown above the pre-signing
// content. It returns nil when the template has no enabled header.
func (s *PreSigningService) resolvePreviewHeader(
	ctx context.Context,
	header *portabledoc.DocumentHeader,
	injectables map[string]any,
	signerRoleValues map[string]port.SignerRoleValue,
) *documentuc.PreSigningHeaderDTO {
	if header == nil || !header.Enabled {
		return nil
	}

	dto := &documentuc.PreSigningHeaderDTO{
		Layout:      previewHeaderLayout(header.Layout),
		ImageURL:    s.resolvePreviewHeaderImage(ctx, header, injectables),
		ImageWidth:  positiveIntOrNil(header.ImageWidth),
		ImageHeight: positiveIntOrNil(header.ImageHeight),
	}
	if dto.ImageURL != "" {
		dto.ImageAlt = header.ImageAlt
	} else {
		dto.ImageWidth, dto.ImageHeight = nil, nil
	}

	if nodes := header.TextNodes(); len(nodes) > 0 {
		docType := header.Content.Type
		if docType == "" {
			docType = "doc"
		}
		content, err := json.Marshal(&portabledoc.ProseMirrorDoc{
			Type:    docType,
			Content: resolvePreviewNodes(nodes, injectables, signerRoleValues),
		})
		if err != nil {
			slog.WarnContext(ctx, "failed to serialize preview header text", slog.String("error", err.Error()))
		} else {
			dto.Content = content
		}
	}

	return dto
}

// resolvePreviewHeaderImage mirrors the PDF renderer's header image source
// resolution (an injectable value from the snapshot overrides the static URL)
// and returns a src the browser can load, or "" when there is none.
func (s *PreSigningService) resolvePreviewHeaderImage(
	ctx context.Context,
	header *portabledoc.DocumentHeader,
	injectables map[string]any,
) string {
	if !header.HasImage() {
		return ""
	}

	src := ""
	if header.ImageURL != nil {
		src = *header.ImageURL
	}
	if header.ImageInjectableID != nil && *header.ImageInjectableID != "" {
		if value, ok := injectables[*header.ImageInjectableID]; ok {
			src = ""
			if value != nil {
				src = strings.TrimSpace(fmt.Sprintf("%v", value))
			}
		}
	}

	switch {
	case src == "":
		return ""
	case strings.HasPrefix(src, "http://"), strings.HasPrefix(src, "https://"), strings.HasPrefix(src, "data:"):
		return src
	case strings.HasPrefix(src, storageURLPrefix):
		return s.storageImageDataURL(ctx, strings.TrimPrefix(src, storageURLPrefix))
	default:
		slog.WarnContext(ctx, "unsupported header image source for preview")
		return ""
	}
}

// storageImageDataURL downloads a gallery image the way the PDF renderer does
// and inlines it as a data URL. It returns "" when the image cannot be loaded.
func (s *PreSigningService) storageImageDataURL(ctx context.Context, key string) string {
	if s.storageAdapter == nil || key == "" {
		return ""
	}

	data, err := s.storageAdapter.Download(ctx, &port.StorageRequest{
		Key:         key,
		Environment: entity.EnvironmentProd,
	})
	if err != nil {
		slog.WarnContext(ctx, "header image not found for preview",
			slog.String("key", key),
			slog.String("error", err.Error()),
		)
		return ""
	}
	if len(data) == 0 || len(data) > maxPreviewHeaderImageBytes {
		slog.WarnContext(ctx, "header image size not suitable for preview",
			slog.String("key", key),
			slog.Int("bytes", len(data)),
		)
		return ""
	}

	contentType := http.DetectContentType(data)
	if strings.HasSuffix(strings.ToLower(key), ".svg") {
		contentType = "image/svg+xml"
	}
	return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(data)
}

func previewHeaderLayout(layout string) string {
	switch layout {
	case portabledoc.HeaderLayoutImageRight, portabledoc.HeaderLayoutImageCenter:
		return layout
	default:
		return portabledoc.HeaderLayoutImageLeft
	}
}

func positiveIntOrNil(v *int) *int {
	if v == nil || *v <= 0 {
		return nil
	}
	value := *v
	return &value
}
