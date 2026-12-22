package report

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/marcuoli/go-document-docx/document"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func TestShortTableKeepsHeaderAtPageBoundary(t *testing.T) {
	for _, n := range []int{1, 3} {
		t.Run(fmt.Sprintf("%d rows", n), func(t *testing.T) {
			var d Document
			// A4 with the default margins leaves about 734 points of content.
			// A header could fit in the remaining space without any body rows.
			d.body.WriteString(`<div style="height:722pt"></div>`)
			d.AddTable(paginationTable(n))
			markup := d.body.String()
			if n == 1 && (strings.Contains(markup, "<thead>") || strings.Count(markup, `role="columnheader"`) != 2) {
				t.Fatalf("single-row table has incorrect header markup: %s", markup)
			}
			if n > 1 && !strings.Contains(markup, "<thead>") {
				t.Fatal("multirow table lost its continuation header")
			}

			pdf := renderTableForPagination(t, &d)
			if pdf.PageCount != 2 {
				t.Fatalf("got %d pages, want 2", pdf.PageCount)
			}
			for i := 1; i <= 2; i++ {
				page, _, _, err := pdf.PageDict(t.Context(), i, false)
				if err != nil {
					t.Fatal(err)
				}
				contents, err := pdf.PageContent(page, i)
				if err != nil && !errors.Is(err, model.ErrNoContent) {
					t.Fatal(err)
				}
				hasTableInk := bytes.Contains(contents, []byte("BT")) || bytes.Contains(contents, []byte(" re"))
				if hasTableInk != (i == 2) {
					t.Errorf("page %d: table ink = %t, want %t", i, hasTableInk, i == 2)
				}
			}
		})
	}
}

func TestLongTableRetainsContinuationHeaders(t *testing.T) {
	var d Document
	d.AddTable(paginationTable(108))
	// Tag the synthetic header with a PDF link annotation so the test can
	// count the actual rendered headers independently of font encoding.
	markup := strings.Replace(d.body.String(), ">Field</th>", `><a href="https://example.invalid/field">Field</a></th>`, 1)
	d.body.Reset()
	d.body.WriteString(markup)
	pdf := renderTableForPagination(t, &d)
	if pdf.PageCount < 2 {
		t.Fatal("fixture did not exercise continuation pages")
	}
	for i := 1; i <= pdf.PageCount; i++ {
		page, _, _, err := pdf.PageDict(t.Context(), i, false)
		if err != nil {
			t.Fatal(err)
		}
		links, err := pdf.DereferenceArray(page["Annots"])
		if err != nil {
			t.Fatal(err)
		}
		if len(links) != 1 {
			t.Errorf("page %d: got %d header links, want one", i, len(links))
		}
	}
}

func paginationTable(n int) document.Table {
	rows := make([][]document.Cell, n)
	for i := range rows {
		rows[i] = []document.Cell{{Text: fmt.Sprintf("Record %d", i+1)}, {Text: "Equal"}}
	}
	return document.Table{Headers: []string{"Field", "Outcome"}, Widths: []int{3000, 3000}, Rows: rows}
}

func renderTableForPagination(t *testing.T, d *Document) *model.Context {
	t.Helper()
	var output bytes.Buffer
	if err := d.Source(Options{}).Write(t.Context(), &output); err != nil {
		t.Fatal(err)
	}
	pdf, err := api.ReadContext(t.Context(), bytes.NewReader(output.Bytes()), model.NewStatelessConfiguration())
	if err != nil {
		t.Fatal(err)
	}
	if err := pdf.EnsurePageCount(); err != nil {
		t.Fatal(err)
	}
	return pdf
}
