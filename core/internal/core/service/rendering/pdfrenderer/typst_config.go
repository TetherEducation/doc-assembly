package pdfrenderer

// TypstDesignTokens holds all configurable design values for Typst output.
type TypstDesignTokens struct {
	// Base typography
	FontStack        []string // Default font family chain
	BaseFontSize     string   // Base font size (e.g., "12pt")
	BaseTextColor    string   // Default text color hex (e.g., "#333333")
	ParagraphLeading string   // Line spacing within paragraphs (e.g., "0.50em")
	ParagraphSpacing string   // Spacing between paragraphs (e.g., "1.5em")

	// Heading styles (level 1-6)
	HeadingSizes  [6]string // Font sizes per heading level
	HeadingWeight string    // Font weight for all headings

	// Block elements
	BlockquoteFill        string // Blockquote background color
	BlockquoteStrokeColor string // Blockquote left border color
	HRStrokeColor         string // Horizontal rule color
	HighlightDefaultColor string // Default highlight/marker color
	LinkColor             string // Hyperlink text color hex; links are also underlined

	// Table defaults
	TableStrokeColor       string // Table border color
	TableHeaderFillDefault string // Default table header background
	TableCellInset         string // Cell padding (e.g., "(x: 6pt, y: 12pt)") - fallback for editable tables
	TableHeaderCellInset   string // Header cell padding for injector tables (e.g., "(x: 8pt, y: 12pt)")
	TableBodyCellInset     string // Body cell padding for injector tables (e.g., "(x: 8pt, y: 10pt)")

	// Placeholder styling (missing injectable)
	PlaceholderFillBg    string // Placeholder block background
	PlaceholderStroke    string // Placeholder block border color
	PlaceholderTextColor string // Placeholder text color
}

// DefaultDesignTokens returns the built-in design tokens matching the current rendering output.
func DefaultDesignTokens() TypstDesignTokens {
	return TypstDesignTokens{
		FontStack:        []string{"Inter", "Arial", "Helvetica Neue", "Liberation Sans", "Libertinus Serif"},
		BaseFontSize:     "12pt",
		BaseTextColor:    "#333333",
		ParagraphLeading: "0.50em",
		ParagraphSpacing: "1.5em",

		HeadingSizes:  [6]string{"24pt", "20pt", "16pt", "14pt", "12pt", "11pt"},
		HeadingWeight: "600",

		BlockquoteFill:        "#f9f9f9",
		BlockquoteStrokeColor: "luma(200)",
		HRStrokeColor:         "luma(200)",
		HighlightDefaultColor: "#ffeb3b",
		LinkColor:             "#0563C1",

		TableStrokeColor:       "luma(200)",
		TableHeaderFillDefault: "#f5f5f5",
		TableCellInset:         "(x: 6pt, y: 12pt)",
		TableHeaderCellInset:   "(x: 6pt, y: 12pt)",
		TableBodyCellInset:     "(x: 6pt, y: 10pt)",

		PlaceholderFillBg:    "#fff3cd",
		PlaceholderStroke:    "#ffc107",
		PlaceholderTextColor: "#856404",
	}
}
