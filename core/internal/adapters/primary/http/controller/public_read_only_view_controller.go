package controller

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/TetherEducation/doc-assembly/core/internal/adapters/primary/http/dto"
	documentuc "github.com/TetherEducation/doc-assembly/core/internal/core/usecase/document"
)

// PublicReadOnlyViewController handles public read-only document view endpoints.
// These endpoints do not require JWT authentication; they are validated by VIEW_ONLY token only.
type PublicReadOnlyViewController struct {
	readOnlyViewUC documentuc.ReadOnlyViewUseCase
}

// NewPublicReadOnlyViewController creates a new public read-only view controller.
func NewPublicReadOnlyViewController(readOnlyViewUC documentuc.ReadOnlyViewUseCase) *PublicReadOnlyViewController {
	return &PublicReadOnlyViewController{readOnlyViewUC: readOnlyViewUC}
}

// RegisterRoutes registers public read-only view routes.
// These routes are NOT behind the auth middleware chain.
func (c *PublicReadOnlyViewController) RegisterRoutes(router gin.IRouter) {
	public := router.Group("/public/view")
	{
		public.GET("/:token", c.GetReadOnlyView)
		public.GET("/:token/pdf", c.GetReadOnlyViewPDF)
		public.HEAD("/:token/pdf", c.HeadReadOnlyViewPDF)
	}
}

// GetReadOnlyView returns the current read-only view state for a given access token.
// @Summary Get public read-only view
// @Description Returns read-only document metadata and content/PDF mode for a VIEW_ONLY token.
// @Tags Public Read-Only View
// @Produce json
// @Param token path string true "Read-only view token"
// @Success 200 {object} dto.ReadOnlyViewResponse
// @Failure 401 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /public/view/{token} [get]
func (c *PublicReadOnlyViewController) GetReadOnlyView(ctx *gin.Context) {
	token := ctx.Param("token")

	resp, err := c.readOnlyViewUC.GetReadOnlyView(ctx.Request.Context(), token)
	if err != nil {
		handlePublicError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.NewReadOnlyViewResponse(resp))
}

// GetReadOnlyViewPDF serves the read-only PDF for a given access token, inline
// by default or as an attachment when ?download=1 is set.
// @Summary Get public read-only view PDF
// @Description Returns the document PDF for a VIEW_ONLY token when the document is in PDF mode. With download=1 (or true) the response is sent as an attachment so the browser saves it instead of displaying it.
// @Tags Public Read-Only View
// @Produce application/pdf
// @Param token path string true "Read-only view token"
// @Param download query bool false "Send the PDF as an attachment (download) instead of inline"
// @Success 200 {file} binary
// @Failure 401 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /public/view/{token}/pdf [get]
func (c *PublicReadOnlyViewController) GetReadOnlyViewPDF(ctx *gin.Context) {
	token := ctx.Param("token")

	pdfBytes, filename, err := c.readOnlyViewUC.GetReadOnlyViewPDF(ctx.Request.Context(), token)
	if err != nil {
		handlePublicError(ctx, err)
		return
	}

	writeReadOnlyPDFHeaders(ctx, filename, len(pdfBytes), wantsDownload(ctx))
	ctx.Data(http.StatusOK, "application/pdf", pdfBytes)
}

// HeadReadOnlyViewPDF returns PDF metadata without a body for browser/PDF.js probes.
func (c *PublicReadOnlyViewController) HeadReadOnlyViewPDF(ctx *gin.Context) {
	token := ctx.Param("token")

	pdfBytes, filename, err := c.readOnlyViewUC.GetReadOnlyViewPDF(ctx.Request.Context(), token)
	if err != nil {
		handlePublicError(ctx, err)
		return
	}

	writeReadOnlyPDFHeaders(ctx, filename, len(pdfBytes), wantsDownload(ctx))
	ctx.Status(http.StatusOK)
}

func writeReadOnlyPDFHeaders(ctx *gin.Context, filename string, size int, download bool) {
	dispositionType := "inline"
	if download {
		dispositionType = "attachment"
	}
	ctx.Header("Content-Disposition", contentDisposition(dispositionType, filename))
	ctx.Header("Content-Length", fmt.Sprintf("%d", size))
	ctx.Header("Content-Type", "application/pdf")
}

// wantsDownload reports whether the request asked for the PDF as an attachment.
func wantsDownload(ctx *gin.Context) bool {
	v := ctx.Query("download")
	return v == "1" || strings.EqualFold(v, "true")
}

// contentDisposition builds a Content-Disposition value whose quoted filename
// is plain printable ASCII. When the filename had to be altered to get there
// (quotes, backslashes, control or non-ASCII characters), the original is also
// sent as an RFC 5987 filename* parameter so accented titles survive.
func contentDisposition(dispositionType, filename string) string {
	fallback := asciiFilename(filename)
	if fallback == filename {
		return fmt.Sprintf("%s; filename=\"%s\"", dispositionType, fallback)
	}
	return fmt.Sprintf("%s; filename=\"%s\"; filename*=UTF-8''%s", dispositionType, fallback, rfc5987Encode(filename))
}

func asciiFilename(filename string) string {
	var b strings.Builder
	for _, r := range filename {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
			b.WriteByte('_')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// rfc5987Encode percent-encodes every byte outside RFC 5987's attr-char set.
func rfc5987Encode(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isAttrChar(c) {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&0x0f])
	}
	return b.String()
}

func isAttrChar(c byte) bool {
	switch {
	case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9':
		return true
	}
	return strings.IndexByte("!#$&+-.^_`|~", c) >= 0
}
