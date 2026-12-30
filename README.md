# go-document-pdf

Publish a PDF from a native Windows Word export source or a portable Go renderer.
The caller supplies content and artwork. The package selects the renderer. PDF publication is independent of
DOCX field refresh. Portable tables support explicit neutral body row bands through the shared table model.

The module and release builds require Go 1.27.5. The selected go-atomicfile
release sets the same source compatibility floor for this dependency graph.

```go
source := htmlpdf.New([]byte("<h1>Report</h1><p>Assessment results</p>"),
    htmlpdf.Options{Title: "Report", ContentsTitle: "Contents"})
receipt, err := pdf.Save(ctx, "report.pdf", false, pdf.Sources{
    PortablePDF: source,
})
```

Import `github.com/marcuoli/go-document-pdf` as `pdf` and
`github.com/marcuoli/go-document-pdf/htmlpdf` as `htmlpdf`.

On Windows a caller can also supply its Word export source in `WordPDF`.
The package selects that source when available. The portable source is used
on other platforms and when Word reports that its automation is unavailable
before anything is written. A failed render preserves an existing PDF.

The portable renderer uses inline HTML and generates its own pagination, bookmark
destinations and TOC. Use licensed fonts covering the characters in your report.
The package uses gowkhtmltopdf for HTML layout and the shared document publication
transaction for installation. The Word adapter is supplied by the caller so the
existing DOCX Word SDK can own all Office automation.

## PDF file properties

Set PDF file properties with the same renderer selection and atomic publication
as the corresponding existing entry points.

~~~go
receipt, err := pdf.SaveWithMetadata(ctx, "report.pdf", false, pdf.Sources{
    PortablePDF: source,
}, pdf.Metadata{
    Title:          "Assessment report",
    Author:         "Report author",
    Subject:        "Assessment results",
    Keywords:       "assessment, database",
    LastModifiedBy: "Report reviewer",
    Created:        createdAt,
    Modified:       modifiedAt,
})
~~~

Use SaveFromDOCXWithMetadata or SavePortableFromDOCXWithMetadata when the input
is a finalized DOCX. Each takes Metadata as the last argument. These forms keep
the existing renderer and DOCX receipt behavior.

Empty fields preserve renderer properties. Title, author, subject, keywords and
dates are available through PDF Info and XMP. Dates use UTC at whole-second
precision. LastModifiedBy is a custom XMP property in pdf.MetadataNamespace. A
viewer needs XMP support to display it. The renderer supplies PDF Creator and
Producer. Metadata is applied before atomic publication and requires unsigned,
unencrypted renderer output.


## Structured reports

Build a portable document with the same table and text-run types used by
go-document-docx. The PDF package escapes the text, applies the selected
column widths and renders links, the cover and running page bands.

Use `CodeTableWithBodyStyle` to set a monospaced body size in half-points
and optional letter spacing in twips while retaining the filename header.
Styled code tables repeat that header as their lines flow over pages.
Call `UseUniformTableHeaders` before taking the source snapshot to retain
standard 8-point headers when individual tables change their body sizes.
For a regular table, set `document.Table.HeaderFontSize` to override just its
headers. Sizes are in half-points, so `12` gives 6 points and `0` keeps the
existing header sizing behavior. The renderer can move a short table as a
unit at a page boundary. Tables with multiple body rows repeat their headers
on continuation pages. A table with one body row uses a single header to
avoid duplicate labels. If that row is taller than a page, later pages do
not repeat the header.

For grouped headings, supply `HeaderRows` instead of `Headers`. For example,
use `{{Text: "Region", ColSpan: 2}}` as the first row and
`{{Text: "City"}, {Text: "Population"}}` as the second. Set one width per
leaf column, such as `Widths: []int{2000, 4000}`. Spanning labels are centered
unless the cell specifies an alignment. Both rows repeat together for tables
with multiple body rows. In headers and body rows, zero and one each cover
one column. Omit placeholders after a span. Each row must cover the grid
exactly or writing the report fails.

When a new headed section follows a regular table and its first regular
table has multiple header and body rows, the section starts on a fresh
page. This keeps its heading and introduction with the grouped table and
prevents split header groups at the preceding page boundary. An explicit
`PageBreak` already starts a fresh layout and does not add another break.

After 120 or more regular table body rows since the last page break, the
next heading starts a fresh page. This isolates the next section from
late header placement on preceding continuation pages. Long tables still
flow across as many pages as needed.

```go
var body report.Document
body.BookmarkNext("Summary")
body.Heading("Summary", 1)
body.AddTable(document.Table{
    Headers: []string{"Property", "Value"},
    Widths:  []int{3600, 6000}, // Twips, matching the Word table model.
    Rows:    [][]document.Cell{{{Text: "Region"}, {Text: "West"}}},
})
portable := body.Source(report.Options{
    Title:         "Assessment",
    ContentsTitle: "Contents",
    Cover:         &report.Cover{Subtitle: "Quarterly review"},
    Footer:        &report.Footer{Label: "Technical Brief", Text: "Assessment"},
})
receipt, err := pdf.SaveFromDOCX(ctx, pdfPath, docxPath, docxReceipt, portable, false)
```

Import `github.com/marcuoli/go-document-pdf/report` as `report` and
`github.com/marcuoli/go-document-docx/document` as `document`.
Supply caller-owned PNGs in the cover, header and footer options when needed.
Set `Cover.CenteredLogo` to place a second PNG at the page centerline with a
caller-supplied top position and maximum width and height in millimeters.
The image is scaled to fit its bounds with its aspect ratio. After PNG
resampling, pass the original pixel dimensions in AspectWidth and AspectHeight
to retain the original physical proportions.
Set `Cover.Compact` for dense cover details. This shortens the title block and
reduces the type size and spacing. If supplied, centered artwork should fit above
the compact text block, which starts 85 mm from the top of the A4 page.

Use `Document.ParagraphRunsWithLayout` for literal colored runs with a left
indent, extra space after the paragraph, or keep-with-next behavior. Layout
distances use twips and default to the existing paragraph spacing.

The structured contents follows the cover and any opening sections, and links
to the opening and report headings. Use `Options.Opening` for introductory
sections, `Document.PageBreak` to start a new body page, and `Options.Closing`
for a separate closing page. To supply a designed final page, set
`Options.ClosingPageHTML` to complete inline HTML instead of
`Options.Closing`. This page starts separately and omits running headers,
footers and the contents entry. Embed any needed artwork as data URLs.
Sections support paragraphs and external HTTP,
HTTPS and mail links.
`SaveFromDOCX` verifies the published DOCX bytes staged for Word. The Office
automation continues to use the shared Word adapter. Call `SavePortableFromDOCX`
with the same arguments to select the portable layout on every platform.
PDFs can be published
independently of any DOCX field-refresh operation. The structured portable
source uses Segoe UI Symbol for arrows, checks and crosses, and Segoe UI
Emoji for warnings, when the matching regular faces are embedded in the
published DOCX. The portable PDF uses the warning glyph's outline and the
report's text color. Missing faces use the renderer's default fonts.

The circled information mark (ⓘ, U+24D8) uses the bundled regular face of
[Noto Sans Symbols v2.003](https://github.com/notofonts/symbols/releases/tag/NotoSansSymbols-v2.003).
It works offline and is staged only for renders that contain this mark.
Include the [font copyright and SIL Open Font License](internal/reportfonts/noto/OFL.txt)
when redistributing software that contains this font.

PDFs omit automatic status ScreenTips. Word exports a private copy with those
generated links removed, so the original DOCX keeps its ScreenTips. The PDF
keeps its visible status symbols and authored navigation destinations.
