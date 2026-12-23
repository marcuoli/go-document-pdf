package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/marcuoli/go-document-docx/document"
)

func TestInformationMarkPDF(t *testing.T) {
	var d Document
	cell := document.Cell{Runs: []document.CellRun{
		{Text: "✔", TextColor: "2E7D32"},
		{Text: "ⓘ", TextColor: "1565C0"},
	}}
	d.AddTable(document.Table{Headers: []string{"Result"}, Widths: []int{3000}, Rows: [][]document.Cell{{cell}}})
	pdf := renderTableForPagination(t, &d)
	page, _, _, err := pdf.PageDict(t.Context(), 1, false)
	if err != nil {
		t.Fatal(err)
	}
	body, err := pdf.PageContent(page, 1)
	if err != nil {
		t.Fatal(err)
	}
	// Test the actual text operators. HTML alone still had the correct rune
	// when the default PDF font silently emitted a question mark.
	rest := body
	for _, op := range []string{"0.18 0.49 0.196 rg", "<2714> Tj", "0.082 0.396 0.753 rg", "<24D8> Tj"} {
		var found bool
		_, rest, found = bytes.Cut(rest, []byte(op))
		if !found {
			t.Fatalf("missing or out of order %q in %s", op, body)
		}
	}
	resources, err := pdf.DereferenceDict(page["Resources"])
	if err != nil {
		t.Fatal(err)
	}
	fonts, err := pdf.DereferenceDict(resources["Font"])
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range fonts {
		font, err := pdf.DereferenceDict(ref)
		if err != nil {
			t.Fatal(err)
		}
		base := font.NameEntry("BaseFont")
		if base == nil || !strings.Contains(*base, "NotoSansSymbols") || font["ToUnicode"] == nil {
			continue
		}
		cmap, _, err := pdf.DereferenceStreamDict(font["ToUnicode"])
		if err != nil {
			t.Fatal(err)
		}
		if err := cmap.Decode(); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(cmap.Content, []byte("<24D8> <24D8>")) {
			return
		}
	}
	t.Fatal("missing circled information mark in the PDF font's Unicode map")
}
