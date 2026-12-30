package report

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/marcuoli/go-document-docx/document"
)

// Exercise both a new headed section and a table left in the same flow.
func groupedAfterSummary(extra int, wide, headed bool) *Document {
	d := new(Document)
	d.UseUniformTableHeaders()
	d.Heading("Order summary", 1)
	summary := paginationTable(17)
	summary.Widths = []int{3000, 6746}
	d.AddTable(summary)
	if extra > 0 {
		fmt.Fprintf(&d.body, `<div style="height:%dpt"></div>`, extra)
	}
	if headed {
		d.Heading("Orders by region", 2)
	} else {
		d.Paragraph("Orders by region")
	}
	d.ParagraphWithNext("The following rows compare the latest order quantities and dates by store and product.")
	table := groupedTable(29)
	table.Widths = []int{661, 2954, 1055, 854, 1287, 854, 1287, 780}
	if wide {
		table.Widths = append([]int{560}, table.Widths...)
		table.Widths[2] -= 560
		table.HeaderRows[0] = append([]document.Cell{{}}, table.HeaderRows[0]...)
		table.HeaderRows[1] = append([]document.Cell{{Text: "Site"}}, table.HeaderRows[1]...)
	}
	for i, row := range table.Rows {
		row[1].Text = strings.Repeat("ORDER_", 10)
		row[2].Text = "REGIONAL_UNIT_01"
		row[4].Text = "2026-01-01 18:30:00"
		row[6].Text = "2026-02-01 11:30:00"
		if wide {
			table.Rows[i] = append([]document.Cell{{Text: "01"}}, row...)
		}
	}
	d.AddTable(table)
	d.Paragraph("Notes: only completed orders are counted.")
	return d
}

func TestGroupedTableAfterSummary(t *testing.T) {
	// At 60pt the eight-column case previously panicked. Other offsets
	// completed with the summary painted a second time over the table.
	for _, extra := range []int{0, 60, 80, 390, 400, 410, 430} {
		for _, wide := range []bool{false, true} {
			t.Run(fmt.Sprintf("offset%d/wide%t", extra, wide), func(t *testing.T) {
				pdf := renderTableForPagination(t, groupedAfterSummary(extra, wide, extra != 0))
				if pdf.PageCount < 2 || pdf.PageCount > 4 {
					t.Fatalf("unexpected page count %d", pdf.PageCount)
				}
				var all []byte
				// This ASCII fixture uses the renderer's literal PDF text operators.
				// Check the actual page streams, without changing pagination with links.
				for i := 1; i <= pdf.PageCount; i++ {
					page, _, _, err := pdf.PageDict(t.Context(), i, false)
					if err != nil {
						t.Fatal(err)
					}
					content, err := pdf.PageContent(page, i)
					if err != nil {
						t.Fatal(err)
					}
					all = append(all, content...)
					want := 0
					if bytes.Contains(content, []byte("(Row ")) {
						want = 1
					}
					for _, label := range []string{"East", "West", "Units", "Sales"} {
						if got := bytes.Count(content, []byte("("+label+") Tj")); got != want {
							t.Errorf("page %d: got %d %q labels, want %d", i, got, label, want)
						}
					}
				}
				for _, label := range []string{"Order summary", "Record 17", "Orders by region", "Notes: only completed orders are counted."} {
					if got := bytes.Count(all, []byte("("+label+") Tj")); got != 1 {
						t.Errorf("%q rendered %d times", label, got)
					}
				}
				for row := 1; row <= 29; row++ {
					if got := bytes.Count(all, fmt.Appendf(nil, "(Row %03d) Tj", row)); got != 1 {
						t.Errorf("row %d rendered %d times", row, got)
					}
				}
			})
		}
	}
}

func TestGroupedSectionBoundary(t *testing.T) {
	for _, tc := range []struct {
		name     string
		explicit bool
		table    document.Table
		parts    int
	}{
		{"group", false, groupedTable(3), 1},
		{"explicit", true, groupedTable(3), 1},
		{"single body", false, groupedTable(1), 0},
		{"plain", false, paginationTable(3), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var d Document
			d.AddTable(paginationTable(2))
			if tc.explicit {
				d.PageBreak()
			}
			d.Heading("Section", 1)
			d.Heading("Details", 2)
			d.ParagraphWithNext("Read together")
			d.AddTable(tc.table)
			if len(d.bodyParts) != tc.parts || !strings.Contains(d.body.String(), ">Section</h1>") || !strings.Contains(d.body.String(), ">Read together</p>") {
				t.Fatalf("section split: %d prior parts, %s", len(d.bodyParts), d.body.String())
			}
		})
	}
}
