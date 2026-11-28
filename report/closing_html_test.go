package report

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
)

func TestClosingHTMLPreservesNavigationAndExternalLinks(t *testing.T) {
	var body Document
	body.Heading("Body heading", 1)
	body.Paragraph("Body text")
	options := Options{
		ContentsTitle:   "Contents",
		Footer:          &Footer{Text: "Running footer"},
		ClosingPageHTML: []byte(`<html><body><h1>Contact</h1><a href="https://example.org/contact">Contact page</a></body></html>`),
	}
	source := body.Source(options)
	copy(options.ClosingPageHTML, bytes.ReplaceAll(options.ClosingPageHTML, []byte("example.org"), []byte("example.net")))
	var output bytes.Buffer
	if err := source.Write(t.Context(), &output); err != nil {
		t.Fatal(err)
	}
	pages := regexp.MustCompile(`/Type\s*/Page\b`).FindAll(output.Bytes(), -1)
	if len(pages) != 3 || !bytes.Contains(output.Bytes(), []byte("/Outlines")) ||
		!bytes.Contains(output.Bytes(), []byte("https://example.org/contact")) {
		t.Fatal("expected contents, body and linked closing pages with navigation")
	}
	options.Closing = []Section{{Heading: "Closing section"}}
	if err := body.Source(options).Write(t.Context(), &output); err == nil || !strings.Contains(err.Error(), "mutually exclusive") {
		t.Fatalf("conflicting closing options were accepted: %v", err)
	}
}
