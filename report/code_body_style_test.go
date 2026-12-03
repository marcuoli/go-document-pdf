package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/marcuoli/go-document-docx/document"
)

func TestCodeTableBodyStyleKeepsLiteralAndHeader(t *testing.T) {
	var d Document
	d.CodeTableWithBodyStyle("literal <file>", "A&  B\nC<D", CodeBodyStyle{Size: 14, LetterSpacingTwips: -9})
	d.CodeTable("default", "A&  B\nC<D")
	body := d.body.String()
	styled := "<th>literal &lt;file&gt;</th></tr></thead><tbody><tr class=\"code-line\"><td><pre style=\"font-size:7.0pt;letter-spacing:-0.45pt;\">A&amp;  B</pre></td></tr>"
	next := "<tr class=\"code-line\"><td><pre style=\"font-size:7.0pt;letter-spacing:-0.45pt;\">C&lt;D</pre></td></tr>"
	standard := "<th>default</th></tr></thead><tbody><tr><td><pre>A&amp;  B<br>C&lt;D</pre>"
	if !strings.Contains(body, styled+next) || !strings.Contains(body, standard) {

		t.Fatalf("unexpected table markup: %s", body)
	}
	var out bytes.Buffer
	if err := d.Source(Options{}).Write(t.Context(), &out); err != nil || !bytes.HasPrefix(out.Bytes(), []byte("%PDF-")) {
		t.Fatalf("styled code did not render to PDF: %v", err)
	}
}

func TestUniformTableHeadersKeepBodySizes(t *testing.T) {
	var d Document
	d.AddTable(document.Table{Headers: []string{"Label"}, Widths: []int{2000}, Rows: [][]document.Cell{{{Text: "Value"}}}, FontSize: 30})
	d.CodeTableWithBodyStyle("Filename", "literal", CodeBodyStyle{Size: 14})
	original := d.Source(Options{}).(portableSource)
	d.UseUniformTableHeaders()
	uniform := d.Source(Options{}).(portableSource)
	for _, tc := range []struct {
		source  portableSource
		uniform bool
	}{{original, false}, {uniform, true}} {
		markup := string(tc.source.pages[0].HTML)
		if strings.Contains(markup, uniformTableHeaderStyle) != tc.uniform ||
			!strings.Contains(markup, ";font-size:15.0pt") || !strings.Contains(markup, "font-size:7.0pt;") {
			t.Fatalf("header policy changed table body typography: %s", markup)
		}
	}
}

func TestCodeBodyStyleRejectsInvalidSize(t *testing.T) {
	var d Document
	d.CodeTableWithBodyStyle("file", "literal", CodeBodyStyle{Size: 11})
	var out bytes.Buffer
	if err := d.Source(Options{}).Write(t.Context(), &out); err == nil || out.Len() != 0 {
		t.Fatalf("invalid body size emitted bytes: %v", err)
	}
}
