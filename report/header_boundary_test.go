package report

import (
	"strings"
	"testing"
)

func TestHeaderAfterContinuation(t *testing.T) {
	var d Document
	d.AddTable(paginationTable(350))
	// Continuation headers from the preceding table are placed after layout.
	// This spacing used to push the next header across the eighth page boundary.
	d.body.WriteString(`<div style="height:438pt"></div>`)
	d.Heading("Metadata", 2)
	d.Paragraph("Properties in this table.")
	item := paginationTable(4)
	item.Headers[0] = "Property"
	d.AddTable(item)
	// Count the real header and each row without relying on font encoding.
	k := strings.LastIndex(d.body.String(), "<table")
	prefix, markup := d.body.String()[:k], d.body.String()[k:]
	for _, label := range []string{"Property", "Record 1", "Record 2", "Record 3", "Record 4"} {
		markup = strings.Replace(markup, ">"+label+"<", `><a href="https://example.invalid/cell">`+label+"</a><", 1)
	}
	d.body.Reset()
	d.body.WriteString(prefix + markup)
	pdf := renderTableForPagination(t, &d)
	for page := 1; page <= pdf.PageCount; page++ {
		dict, _, _, err := pdf.PageDict(t.Context(), page, false)
		if err != nil {
			t.Fatal(err)
		}
		links, err := pdf.DereferenceArray(dict["Annots"])
		if err != nil {
			t.Fatal(err)
		}
		want := 0
		if page == pdf.PageCount {
			want = 5
		}
		if len(links) != want {
			t.Errorf("page %d: got %d links, want %d (one header and four rows on the final page)", page, len(links), want)
		}
	}
}

func TestTableFlowResetsAtSectionAndExplicitBreak(t *testing.T) {
	var d Document
	d.AddTable(paginationTable(119))
	d.Heading("Same flow", 3)
	if len(d.bodyParts) != 0 {
		t.Fatal("short flow was split")
	}
	d.AddTable(paginationTable(1))
	d.Heading("New flow", 2)
	d.Heading("Details", 3)
	if len(d.bodyParts) != 1 || !strings.Contains(d.body.String(), "New flow") || !strings.Contains(d.body.String(), "Details") {
		t.Fatal("expected one section break after accumulated rows")
	}
	d.AddTable(paginationTable(120))
	d.PageBreak()
	d.Paragraph("Introduction")
	d.Heading("After explicit break", 1)
	if len(d.bodyParts) != 2 {
		t.Fatal("explicit break retained earlier rows")
	}
}

func TestGroupedSectionRestartsFlowCount(t *testing.T) {
	var d Document
	d.AddTable(paginationTable(119))
	d.Heading("Group", 2)
	d.AddTable(groupedTable(3))
	d.Heading("Still together", 2)
	if len(d.bodyParts) != 1 || d.flowRows != 3 {
		t.Fatalf("grouped break retained earlier rows: parts=%d rows=%d", len(d.bodyParts), d.flowRows)
	}
	d.AddTable(paginationTable(117))
	d.Heading("Next section", 2)
	d.AddTable(groupedTable(3))
	if len(d.bodyParts) != 2 || d.flowRows != 3 || !strings.Contains(d.body.String(), "Next section") {
		t.Fatal("long flow and grouped heading should share one break")
	}
}
