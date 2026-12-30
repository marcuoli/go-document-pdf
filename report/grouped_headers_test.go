package report

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/marcuoli/go-document-docx/document"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

func groupedTable(n int) document.Table {
	table := document.Table{
		Widths:   []int{1000, 1100, 1200, 800, 1600, 800, 1600, 900},
		FontSize: 12, HeaderFontSize: 12,
		HeaderRows: [][]document.Cell{
			{{}, {}, {}, {Text: "East", ColSpan: 2, Alignment: "center"}, {Text: "West", ColSpan: 2}, {}},
			{{Text: "Region"}, {Text: "Store"}, {Text: "Department"}, {Text: "Units"}, {Text: "Last order"}, {Text: "Sales"}, {Text: "Last sale"}, {Text: "Result"}},
		},
	}
	for i := 1; i <= n; i++ {
		table.Rows = append(table.Rows, []document.Cell{{Text: fmt.Sprintf("Row %03d", i)}, {Text: "Market"}, {Text: "Kitchen"}, {Text: "123"}, {Text: "2026-01-01"}, {Text: "456"}, {Text: "2026-02-01"}, {Text: "OK"}})
	}
	return table
}

func TestGroupedHeaderLayout(t *testing.T) {
	var d Document
	d.UseUniformTableHeaders()
	d.AddTable(groupedTable(165))
	markup := d.body.String()
	if !strings.Contains(markup, "<thead>") || strings.Count(markup, `colspan="2" style="font-size:6.0pt;text-align:center"`) != 2 || strings.Count(markup, "font-size:6.0pt") != 15 {
		t.Fatalf("missing group styles: %.1100s", markup)
	}
	// PDF link rectangles let us measure the actual label positions without
	// relying on a font's glyph encoding. Measure both groups and their leaves.
	for _, label := range []string{"East", "West", "Units", "Last order", "Sales", "Last sale", "Result"} {
		markup = strings.Replace(markup, ">"+label+"</th>", `><a href="https://example.invalid/header">`+label+"</a></th>", 1)
	}
	d.body.Reset()
	d.body.WriteString(markup)
	pdf := renderTableForPagination(t, &d)
	if pdf.PageCount < 2 {
		t.Fatal("missing continuation page")
	}
	for i := 1; i <= pdf.PageCount; i++ {
		page, _, _, err := pdf.PageDict(t.Context(), i, false)
		if err != nil {
			t.Fatal(err)
		}
		refs, err := pdf.DereferenceArray(page["Annots"])
		if err != nil {
			t.Fatal(err)
		}
		if len(refs) != 7 {
			t.Fatalf("page %d has %d header links, want 7", i, len(refs))
		}
		var boxes []*types.Rectangle
		for _, ref := range refs {
			link, err := pdf.DereferenceDict(ref)
			if err != nil {
				t.Fatal(err)
			}
			rect, err := pdf.DereferenceArray(link["Rect"])
			if err != nil {
				t.Fatal(err)
			}
			boxes = append(boxes, types.RectForArray(rect))
		}
		for k, b := range boxes {
			t.Logf("page %d label %d: %v", i, k, b)
		}
		for j, w := range []float64{40, 80, 40, 80} {
			if got := boxes[j+3].LL.X - boxes[j+2].LL.X; math.Abs(got-w) > 1 {
				t.Errorf("page %d leaf %d width %.2f, want %.2f", i, j, got, w)
			}
		}
		for j, group := range boxes[:2] {
			first := boxes[2+2*j]
			// Leaf labels start at the left padding, 2.5pt inside the grid.
			want := first.LL.X - 2.5 + 60
			if got := (group.LL.X + group.UR.X) / 2; math.Abs(got-want) > 1 || group.LL.Y <= first.UR.Y {
				t.Errorf("page %d group %d at %v, want centered at %.2f above %v", i, j, group, want, first)
			}
		}
	}
}

func TestGroupedHeaderSingleBodyRow(t *testing.T) {
	var d Document
	table := groupedTable(1)
	table.HeaderRows[0][3] = document.Cell{Runs: []document.CellRun{{Text: "A&B", Italic: true}}, ColSpan: 2, Alignment: "right"}
	table.Rows[0] = []document.Cell{{Text: "All", ColSpan: 8}}
	d.body.WriteString(`<div style="height:722pt"></div>`)
	d.AddTable(table)
	html := d.body.String()
	if strings.Contains(html, "<thead>") || strings.Count(html, `role="columnheader"`) != 14 || !strings.Contains(html, `text-align:right"><em>A&amp;B</em>`) || !strings.Contains(html, `<td colspan="8">All</td>`) {
		t.Fatalf("single-row markup: %s", html)
	}
	if n := renderTableForPagination(t, &d).PageCount; n != 2 {
		t.Fatalf("got %d pages, want 2", n)
	}
}

func TestInvalidTableSpans(t *testing.T) {
	for name, mutate := range map[string]func(*document.Table){
		"both":     func(v *document.Table) { v.Headers = make([]string, len(v.Widths)) },
		"negative": func(v *document.Table) { v.HeaderRows[0][0].ColSpan = -1 },
		"overflow": func(v *document.Table) { v.HeaderRows[0][3].ColSpan = math.MaxInt },
		"short":    func(v *document.Table) { v.HeaderRows[0][3].ColSpan = 1 },
		"empty":    func(v *document.Table) { v.HeaderRows[1] = nil },
		"extra":    func(v *document.Table) { v.HeaderRows[1][1].ColSpan = 2 },
		"body":     func(v *document.Table) { v.Rows[0][0].ColSpan = 2 },
	} {
		t.Run(name, func(t *testing.T) {
			var d Document
			table := groupedTable(2)
			mutate(&table)
			d.AddTable(table)
			var out bytes.Buffer
			if err := d.Source(Options{}).Write(t.Context(), &out); err == nil || out.Len() != 0 || d.body.Len() != 0 {
				t.Fatalf("invalid table: err=%v, %d bytes", err, out.Len())
			}
		})
	}
}
