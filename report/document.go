// Package report builds a portable PDF from structured report blocks.
package report

import (
	"fmt"
	"html"
	"slices"
	"strconv"
	"strings"

	"github.com/marcuoli/go-document-docx/document"
)

// Document accumulates report blocks. Its zero value is ready to use. The
// builder is for a single writer. Source takes a snapshot for later rendering.
type Document struct {
	headings            []heading
	body                strings.Builder
	bodyParts           []string
	tableInFlow         bool
	sectionStart        int
	flowRows            int
	bookmarks           []string
	uniformTableHeaders bool
	maxParagraphIndent  int
	err                 error
}

type heading struct {
	text, id string
	level    int
}

func textHTML(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return reportMarks.Replace(strings.ReplaceAll(html.EscapeString(text), "\n", "<br>"))
}

func anchor(name string) string { return html.EscapeString(strings.ToLower(name)) }

// BookmarkNext attaches a case-insensitive internal bookmark to the next
// heading or paragraph. Empty names are ignored.
func (d *Document) BookmarkNext(name string) {
	if name != "" {
		d.bookmarks = append(d.bookmarks, name)
	}
}

// Heading appends a level 1 to 6 heading and adds it to the document outline.
func (d *Document) Heading(text string, level int) {
	// Continuation headers are inserted after the renderer decides where a
	// following table fits. In a long flow those shifts can split its header
	// and trigger a second copy. Start the next section in a fresh layout
	// after roughly two A4 pages of standard 8-point rows. Never split a table.
	const maxFlowRows = 120
	if d.flowRows >= maxFlowRows {
		d.PageBreak()
	} else if d.tableInFlow && d.sectionStart == 0 {
		d.sectionStart = d.body.Len()
	}
	level = min(6, max(1, level))
	id := fmt.Sprintf("portable-section-%d", len(d.headings)+1)
	if len(d.bookmarks) == 0 {
		d.BookmarkNext(id)
	} else {
		id = d.bookmarks[0]
	}
	d.headings = append(d.headings, heading{text, id, level})
	d.paragraph("h"+strconv.Itoa(level), "", text)
}

// PageBreak starts the next report block on a fresh page. Repeated breaks
// and a break after the final block do not produce empty pages.
func (d *Document) PageBreak() {
	if d.body.Len() != 0 {
		d.bodyParts = append(d.bodyParts, d.body.String())
		d.flowRows = 0
		d.body.Reset()
		d.tableInFlow = false
		d.sectionStart = 0
	}
}

// Paragraph appends escaped text, preserving line breaks.
func (d *Document) Paragraph(text string) {
	d.paragraph("p", "", text)
}

// ParagraphWithNext asks the renderer to keep the paragraph with the next block.
func (d *Document) ParagraphWithNext(text string) {
	d.paragraph("p", "lead", text)
}

// ParagraphRuns appends a paragraph made of individually colored text runs.
func (d *Document) ParagraphRuns(runs ...document.ParagraphRun) {
	d.ParagraphRunsWithLayout(document.ParagraphLayout{}, runs...)
}

// ParagraphRunsWithLayout appends literal colored runs with paragraph-wide
// formatting. Distances are in twips and zero keeps the default spacing.
// Invalid formatting is reported when the resulting source is written.
func (d *Document) ParagraphRunsWithLayout(layout document.ParagraphLayout, runs ...document.ParagraphRun) {
	if d.err != nil {
		return
	}
	if err := layout.Validate(); err != nil {
		d.err = err
		return
	}
	d.maxParagraphIndent = max(d.maxParagraphIndent, layout.LeftIndentTwips)
	class := ""
	if layout.KeepNext {
		class = "lead"
	}
	var style strings.Builder
	if indent := layout.LeftIndentTwips; indent != 0 {
		fmt.Fprintf(&style, "margin-left:%.2fpt;", float64(indent)/20)
	}
	if extra := layout.ExtraAfterTwips; extra != 0 {
		// The shared body stylesheet sets the default after-spacing to 5 pt.
		fmt.Fprintf(&style, "margin-bottom:%.2fpt;", 5+float64(extra)/20)
	}
	d.openParagraph("p", class, style.String())
	for _, run := range runs {
		d.run(run.Text, run.TextColor, false)
	}
	d.body.WriteString("</p>")
}

func (d *Document) openParagraph(tag, class, style string) {
	d.body.WriteString("<" + tag)
	if class != "" {
		d.body.WriteString(` class="` + class + `"`)
	}
	if style != "" {
		d.body.WriteString(` style="` + style + `"`)
	}
	if len(d.bookmarks) == 0 {
		d.body.WriteString(">")
		return
	}
	d.body.WriteString(` id="` + anchor(d.bookmarks[0]) + `">`)
	for _, name := range d.bookmarks[1:] {
		d.body.WriteString(`<span id="` + anchor(name) + `"></span>`)
	}
	d.bookmarks = d.bookmarks[:0]
}

func (d *Document) paragraph(tag, class, text string) {
	d.openParagraph(tag, class, "")
	d.body.WriteString(textHTML(text))
	d.body.WriteString("</" + tag + ">")
}

// CodeTable appends a headed block of escaped monospaced text.
func (d *Document) CodeTable(header, code string) {
	d.CodeTableWithBodyStyle(header, code, CodeBodyStyle{})
}

// CodeBodyStyle controls code-table body text. Size uses half-points (12–144),
// with zero inheriting the default. LetterSpacingTwips adds signed twips
// between characters in the range -31680 to 31680. Zero inherits default spacing.
type CodeBodyStyle struct {
	Size               int
	LetterSpacingTwips int
}

// CodeTableWithBodyStyle appends literal monospaced text. Styled tables allow
// the renderer to paginate at line boundaries. The caption keeps its regular
// header style. Invalid typography fails when the source is written.
func (d *Document) CodeTableWithBodyStyle(header, code string, style CodeBodyStyle) {
	if d.err != nil {
		return
	}
	if style.Size != 0 && (style.Size < 12 || style.Size > 144) {
		d.err = fmt.Errorf("code table font size must be zero or 12 to 144 half points")
		return
	}
	if style.LetterSpacingTwips < -31680 || style.LetterSpacingTwips > 31680 {
		d.err = fmt.Errorf("code table character spacing must fit signed twips")
		return
	}
	fmt.Fprintf(&d.body, "<table><thead><tr><th>%s</th></tr></thead><tbody>", textHTML(header))
	if style == (CodeBodyStyle{}) {
		fmt.Fprintf(&d.body, "<tr><td><pre>%s</pre></td></tr></tbody></table>", textHTML(code))
		return
	}
	var typography strings.Builder
	if style.Size != 0 {
		fmt.Fprintf(&typography, "font-size:%.1fpt;", float64(style.Size)/2)
	}
	if style.LetterSpacingTwips != 0 {
		fmt.Fprintf(&typography, "letter-spacing:%.2fpt;", float64(style.LetterSpacingTwips)/20)
	}
	rules := typography.String()
	code = strings.ReplaceAll(strings.ReplaceAll(code, "\r\n", "\n"), "\r", "\n")
	// Moderate-size rows let the table flow across pages without the
	// renderer displacing a very tall cell or dozens of tiny adjacent rows.
	lines := strings.Split(code, "\n")
	for index, line := range lines {
		if line == "" {
			lines[index] = "\u00a0"
		}
	}
	// Bound each row to about 200 points at normal line height, even
	// when callers use the largest permitted font size.
	halfPoints := style.Size
	if halfPoints == 0 {
		halfPoints = 16
	}
	linesPerRow := min(24, 336/halfPoints)
	for group := range slices.Chunk(lines, linesPerRow) {
		fmt.Fprintf(&d.body, "<tr class=\"code-line\"><td><pre style=\"%s\">%s</pre></td></tr>", rules, textHTML(strings.Join(group, "\n")))
	}
	d.body.WriteString("</tbody></table>")
}

// UseUniformTableHeaders uses the report's standard 8-point table header
// typography even when a table specifies a different font size for its body.
// Call it before taking a Source snapshot.
func (d *Document) UseUniformTableHeaders() {
	d.uniformTableHeaders = true
}

// AddTable renders the shared Word table data using its column widths in
// twips. Cell text, colors, emphasis, tones and internal links are portable.
// Use Headers for plain labels or HeaderRows for a formatted header group.
// ColSpan consumes adjacent widths without placeholders. HeaderFontSize
// overrides the text size across the whole header group.
// Invalid table dimensions or header sizes produce an error when the source is written.
func (d *Document) AddTable(table document.Table) {
	if d.err != nil {
		return
	}
	if (len(table.Headers) == 0) == (len(table.HeaderRows) == 0) {
		d.err = fmt.Errorf("PDF table requires either Headers or HeaderRows")
		return
	}
	if len(table.Widths) == 0 || (len(table.Headers) != 0 && len(table.Widths) != len(table.Headers)) {
		d.err = fmt.Errorf("PDF table requires one width per column")
		return
	}
	if len(table.RowBands) != 0 && len(table.RowBands) != len(table.Rows) {
		d.err = fmt.Errorf("PDF table row bands must match body rows")
		return
	}
	headerSizeStyle := ""
	if size := table.HeaderFontSize; size != 0 {
		if size < 12 || size > 144 {
			d.err = fmt.Errorf("PDF table header font size must be 12..144 half-points")
			return
		}
		headerSizeStyle = fmt.Sprintf(";font-size:%.1fpt", float64(size)/2)
	}
	var width float64
	for _, column := range table.Widths {
		if column <= 0 {
			d.err = fmt.Errorf("PDF table widths must be positive")
			return
		}
		width += float64(column)
	}
	if err := validateSpans(table.HeaderRows, len(table.Widths), "header"); err != nil {
		d.err = err
		return
	}
	if err := validateSpans(table.Rows, len(table.Widths), "body"); err != nil {
		d.err = err
		return
	}
	// After a previous table, the renderer can strand one level of a
	// repeating group at the page foot (#48). Start that section in a new
	// layout, including its headings and introduction. Do not move a table
	// away from an unheaded lead-in or add a break after an explicit one.
	if d.sectionStart > 0 && len(table.HeaderRows) > 1 && len(table.Rows) > 1 {
		body := d.body.String()
		d.bodyParts = append(d.bodyParts, body[:d.sectionStart])
		d.body.Reset()
		d.body.WriteString(body[d.sectionStart:])
		d.flowRows = 0
	}
	d.tableInFlow = true
	d.sectionStart = 0
	headerTag, headerAttrs := "th", ""
	d.flowRows += len(table.Rows)
	singleRow := len(table.Rows) == 1
	hasRows := len(table.Rows) != 0
	if hasRows {
		// Keep the table and following flow in sequence at a page boundary.
		// The renderer permits an oversized block to split.
		d.body.WriteString(`<div class="report-table-block">`)
	}
	if singleRow {
		// The renderer repeats both thead and all-th rows. Here the header
		// travels with the data row, so use column-header roles without
		// triggering continuation header cloning at a page boundary.
		headerTag, headerAttrs = "td", ` class="column-header" role="columnheader"`
	}
	fmt.Fprintf(&d.body, `<table style="width:%.2fpt`, width/20)
	if table.FontSize != 0 {
		fmt.Fprintf(&d.body, ";font-size:%.1fpt", float64(table.FontSize)/2)
	}
	if singleRow {
		d.body.WriteString(`"><tbody>`)
	} else {
		d.body.WriteString(`"><thead>`)
	}
	if len(table.Headers) != 0 {
		d.body.WriteString("<tr>")
		for index, header := range table.Headers {
			fmt.Fprintf(&d.body, `<%s%s style="width:%.4f%%%s">%s</%s>`, headerTag, headerAttrs,
				100*float64(table.Widths[index])/width, headerSizeStyle, textHTML(header), headerTag)
		}
		d.body.WriteString("</tr>")
	} else {
		// Fixed layout needs an unspanned first row for unequal leaf widths.
		// An empty row is skipped during painting, leaving its operation range
		// at zero. Repeating it can then clone the preceding report or overflow
		// the page index (#48). A break marks the row as nonempty and the
		// half-point padding gives it a paint range within the black header.
		d.body.WriteString(`<tr aria-hidden="true">`)
		for _, w := range table.Widths {
			fmt.Fprintf(&d.body, `<%s style="width:%.4f%%;padding:0.25pt 0;border:0;font-size:0.1pt;line-height:0.1pt;background-color:#000"><br></%s>`,
				headerTag, 100*float64(w)/width, headerTag)
		}
		d.body.WriteString("</tr>")
		for _, row := range table.HeaderRows {
			d.body.WriteString("<tr>")
			for _, cell := range row {
				fmt.Fprintf(&d.body, "<%s%s", headerTag, headerAttrs)
				if cell.ColSpan > 1 && cell.Alignment == "" {
					cell.Alignment = "center"
				}
				d.cellContent(cell, strings.TrimPrefix(headerSizeStyle, ";"))
				fmt.Fprintf(&d.body, "</%s>", headerTag)
			}
			d.body.WriteString("</tr>")
		}
	}
	if !singleRow {
		d.body.WriteString("</thead><tbody>")
	}
	for index, row := range table.Rows {
		d.body.WriteString("<tr>")
		for _, cell := range row {
			d.cell(cell, len(table.RowBands) != 0 && table.RowBands[index])
		}
		d.body.WriteString("</tr>")
	}
	d.body.WriteString("</tbody></table>")
	if hasRows {
		d.body.WriteString("</div>")
	}
}

func validateSpans(rows [][]document.Cell, columns int, section string) error {
	for i, row := range rows {
		remaining := columns
		for _, cell := range row {
			// Check against the remainder before subtracting, even for MaxInt.
			span := max(1, cell.ColSpan)
			if cell.ColSpan < 0 || span > remaining {
				return fmt.Errorf("PDF table %s row %d has invalid column span %d", section, i+1, cell.ColSpan)
			}
			remaining -= span
		}
		if remaining != 0 {
			return fmt.Errorf("PDF table %s row %d is missing %d columns", section, i+1, remaining)
		}
	}
	return nil
}

func (d *Document) cell(cell document.Cell, banded bool) {
	d.body.WriteString("<td")
	switch cell.Tone {
	case document.Difference, document.Unavailable:
		d.body.WriteString(` class="` + string(cell.Tone) + `"`)
	default:
		if banded {
			d.body.WriteString(` class="band"`)
		}
	}
	d.cellContent(cell, "")
	d.body.WriteString("</td>")
}

func (d *Document) cellContent(cell document.Cell, style string) {
	if cell.ColSpan > 1 {
		fmt.Fprintf(&d.body, ` colspan="%d"`, cell.ColSpan)
	}
	if cell.Bookmark != "" {
		d.body.WriteString(` id="` + anchor(cell.Bookmark) + `"`)
	}
	switch cell.Alignment {
	case "left", "center", "right", "justify":
		if style != "" {
			style += ";"
		}
		style += "text-align:" + cell.Alignment
	}
	if style != "" {
		d.body.WriteString(` style="` + style + `"`)
	}
	d.body.WriteString(">")
	if cell.LinkTarget != "" {
		d.body.WriteString(`<a href="#` + anchor(cell.LinkTarget) + `">`)
	}
	if cell.Bold {
		d.body.WriteString("<strong>")
	}
	if len(cell.Runs) == 0 {
		d.run(cell.Text, cell.TextColor, false)
	}
	for _, run := range cell.Runs {
		color := run.TextColor
		if color == "" {
			color = cell.TextColor
		}
		d.run(run.Text, color, run.Italic)
	}
	if cell.Bold {
		d.body.WriteString("</strong>")
	}
	if cell.LinkTarget != "" {
		d.body.WriteString("</a>")
	}
}

func (d *Document) run(text, color string, italic bool) {
	if italic {
		d.body.WriteString("<em>")
	}
	colorOK := len(color) == 6 && strings.IndexFunc(color, func(r rune) bool {
		return !strings.ContainsRune("0123456789abcdefABCDEF", r)
	}) == -1
	if colorOK {
		d.body.WriteString(`<span style="color:#` + color + `">`)
	}
	d.body.WriteString(textHTML(text))
	if colorOK {
		d.body.WriteString("</span>")
	}
	if italic {
		d.body.WriteString("</em>")
	}
}
