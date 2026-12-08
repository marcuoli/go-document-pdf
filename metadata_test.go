package pdf

import (
	"bytes"
	"context"
	"crypto/sha512"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/beevik/etree"
	"github.com/marcuoli/go-document-docx/document"
	"github.com/marcuoli/go-document-docx/publication"
	docxreport "github.com/marcuoli/go-document-docx/report"
	pdfreport "github.com/marcuoli/go-document-pdf/report"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

var fixtureMetadata = Metadata{
	Title: "Migração (移行) & <lab>", Author: "José Silva", Subject: "Pós-migração",
	Keywords: "Oracle, avaliação", LastModifiedBy: "Ana <Operações> & QA 👩",
	Created:  time.Date(2026, 12, 8, 9, 2, 3, 456, time.FixedZone("BRT", -3*3600)),
	Modified: time.Date(2026, 12, 8, 12, 4, 5, 0, time.UTC),
}

func readMetadataTestPDF(t *testing.T, data []byte) *model.Context {
	t.Helper()
	conf := model.NewStatelessConfiguration()
	conf.PreserveInfoDict = true
	doc, err := api.ReadAndValidate(t.Context(), bytes.NewReader(data), conf)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func infoText(t *testing.T, doc *model.Context, key string) string {
	t.Helper()
	if doc.Info == nil {
		return ""
	}
	info, err := doc.DereferenceDict(*doc.Info)
	if err != nil {
		t.Fatal(err)
	}
	s, _, err := doc.DereferenceStringEntry(info, key)
	if err != nil {
		t.Fatal(err)
	}
	if s == nil {
		return ""
	}
	return *s
}

func assertFixtureMetadata(t *testing.T, doc *model.Context) {
	t.Helper()
	for key, want := range map[string]string{
		"Title": fixtureMetadata.Title, "Author": fixtureMetadata.Author,
		"Subject": fixtureMetadata.Subject, "Keywords": fixtureMetadata.Keywords,
		"CreationDate": "D:20261208120203Z", "ModDate": "D:20261208120405Z",
		"LastModifiedBy": "",
	} {
		if got := infoText(t, doc, key); got != want {
			t.Errorf("Info %s = %q, want %q", key, got, want)
		}
	}
	root, err := doc.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	xmp, _, err := doc.DereferenceStreamDict(root["Metadata"])
	if err != nil || xmp == nil {
		t.Fatalf("read XMP stream: %v", err)
	}
	if err := doc.DecodeStream(xmp); err != nil {
		t.Fatal(err)
	}
	xml := etree.NewDocument()
	if err := xml.ReadFromBytes(xmp.Content); err != nil {
		t.Fatal(err)
	}
	expect := map[string]string{
		"dc:title": fixtureMetadata.Title, "dc:creator": fixtureMetadata.Author,
		"dc:description": fixtureMetadata.Subject, "pdf:Keywords": fixtureMetadata.Keywords,
		"gdp:LastModifiedBy": fixtureMetadata.LastModifiedBy,
		"xmp:CreateDate":     "2026-12-08T12:02:03Z", "xmp:ModifyDate": "2026-12-08T12:04:05Z",
	}
	for _, description := range xmpRDF(xml.Root()).ChildElements() {
		for _, element := range description.ChildElements() {
			key := element.FullTag()
			want, check := expect[key]
			if !check {
				continue
			}
			text := element.Text()
			if strings.HasPrefix(key, "dc:") {
				item := element.FindElement("./*/li")
				if item == nil || item.NamespaceURI() != rdfNamespace {
					t.Fatalf("missing RDF list item for %s", key)
				}
				text = item.Text()
			}
			prefix, _, _ := strings.Cut(key, ":")
			if text != want || element.NamespaceURI() != propertyNamespaces[prefix] {
				t.Errorf("XMP %s = %q in %s, want %q", key, text, element.NamespaceURI(), want)
			}
			delete(expect, key)
		}
	}
	if len(expect) != 0 {
		t.Errorf("missing XMP properties %v", expect)
	}
}

func TestSavePortableFromDOCXWithMetadata(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	doc, err := document.New(docxreport.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	doc.Heading("Report", 1)
	input := filepath.Join(dir, "report.docx")
	receipt, err := publication.Save(t.Context(), input, false, doc)
	if err != nil {
		t.Fatal(err)
	}
	var report pdfreport.Document
	report.BookmarkNext("first")
	report.Heading("First", 1)
	report.AddTable(document.Table{Headers: []string{"Link"}, Widths: []int{4000}, Rows: [][]document.Cell{
		{{Text: "Back to first", LinkTarget: "first"}},
	}})
	report.PageBreak()
	report.Heading("Second", 1)
	report.Paragraph("Fixed page content")
	originalPath := filepath.Join(dir, "original.pdf")
	source := report.Source(pdfreport.Options{ContentsTitle: "Contents", Title: "Original title"})
	if _, err := SavePortableFromDOCX(t.Context(), originalPath, input, receipt, source, false); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "report.pdf")
	publication, err := SavePortableFromDOCXWithMetadata(t.Context(), output, input, receipt, source, false, fixtureMetadata)
	if err != nil || publication.Backend != Portable || !publication.Installed {
		t.Fatalf("portable publication failed: %+v %v", publication, err)
	}
	original, err := os.ReadFile(originalPath)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if publication.Size != int64(len(actual)) || publication.SHA512 != fmt.Sprintf("%x", sha512.Sum512(actual)) {
		t.Fatal("receipt does not describe the final PDF")
	}
	before, after := readMetadataTestPDF(t, original), readMetadataTestPDF(t, actual)
	assertFixtureMetadata(t, after)
	for _, key := range []string{"Creator", "Producer"} {
		if got, want := infoText(t, after, key), infoText(t, before, key); got != want {
			t.Errorf("Info %s changed from %q to %q", key, want, got)
		}
	}
	beforeBookmarks, err := api.Bookmarks(t.Context(), bytes.NewReader(original), model.NewStatelessConfiguration())
	if err != nil {
		t.Fatal(err)
	}
	afterBookmarks, err := api.Bookmarks(t.Context(), bytes.NewReader(actual), model.NewStatelessConfiguration())
	if len(beforeBookmarks) < 2 || !reflect.DeepEqual(beforeBookmarks, afterBookmarks) || err != nil {
		t.Fatalf("document outline changed: %v => %v (%v)", beforeBookmarks, afterBookmarks, err)
	}
	assertSamePDFPages(t, before, after)
}

func assertSamePDFPages(t *testing.T, before, after *model.Context) {
	t.Helper()
	if before.PageCount != after.PageCount || before.PageCount == 0 {
		t.Fatalf("page count changed: %d => %d", before.PageCount, after.PageCount)
	}
	links := 0
	for i := 1; i <= before.PageCount; i++ {
		left, _, _, err := before.PageDict(t.Context(), i, false)
		if err != nil {
			t.Fatal(err)
		}
		right, _, _, err := after.PageDict(t.Context(), i, false)
		if err != nil {
			t.Fatal(err)
		}
		leftContents, err := before.PageContent(left, i)
		if err != nil {
			t.Fatal(err)
		}
		rightContents, err := after.PageContent(right, i)
		if err != nil || !bytes.Equal(leftContents, rightContents) {
			t.Fatalf("page %d content stream changed: %v", i, err)
		}
		leftAnnots, err := before.DereferenceArray(left["Annots"])
		if err != nil {
			t.Fatal(err)
		}
		rightAnnots, err := after.DereferenceArray(right["Annots"])
		if err != nil || len(leftAnnots) != len(rightAnnots) {
			t.Fatalf("page %d annotations changed: %v", i, err)
		}
		for j, ref := range leftAnnots {
			original, err := before.DereferenceDict(ref)
			if err != nil {
				t.Fatal(err)
			}
			actual, err := after.DereferenceDict(rightAnnots[j])
			if err != nil || !reflect.DeepEqual(original, actual) {
				t.Fatalf("page %d annotation %d changed: %v -> %v (%v)", i, j, original, actual, err)
			}
			links++
		}
	}
	if links == 0 {
		t.Fatal("the fixture has no links to verify")
	}
}

func TestMetadataPublishFailurePreservesDestination(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "report.pdf")
	if err := os.WriteFile(path, []byte("previous report"), 0600); err != nil {
		t.Fatal(err)
	}
	sources := Sources{PortablePDF: publication.FromBytes([]byte("invalid PDF"))}
	result, err := SaveWithMetadata(t.Context(), path, true, sources, Metadata{Author: "Author"})
	if err == nil || result.Installed || result.Backend != "" {
		t.Fatalf("expected PDF parse failure, got %+v %v", result, err)
	}
	sources.PortablePDF = sourceFunc(func(context.Context, io.Writer) error {
		t.Fatal("invalid metadata reached the renderer")
		return nil
	})
	result, err = SaveWithMetadata(t.Context(), path, true, sources, Metadata{Title: "bad\x00title"})
	if err == nil || result.Installed {
		t.Fatalf("invalid XML metadata was accepted: %+v %v", result, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sources.PortablePDF = sourceFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, "partial PDF")
		cancel()
		return err
	})
	result, err = SaveWithMetadata(ctx, path, true, sources, Metadata{Title: "Report"})
	if !errors.Is(err, context.Canceled) || result.Installed {
		t.Fatalf("metadata publication continued after cancellation: %+v %v", result, err)
	}
	actual, err := os.ReadFile(path)
	entries, entriesErr := os.ReadDir(filepath.Dir(path))
	if err != nil || entriesErr != nil || string(actual) != "previous report" || len(entries) != 1 {
		t.Fatalf("failed publication changed destination or left staging: %q %v %v %v", actual, entries, err, entriesErr)
	}
}

func TestXMPKeepsOtherPropertiesAndUsesNamespaceIdentity(t *testing.T) {
	t.Parallel()
	existing := []byte("<m:xmpmeta xmlns:m=\"adobe:ns:meta/\"><r:RDF xmlns:r=\"" + rdfNamespace +
		"\"><r:Description r:about=\"\" xmlns:alt=\"" + propertyNamespaces["dc"] +
		"\" xmlns:custom=\"urn:example:custom\" xmlns:p=\"" + propertyNamespaces["pdf"] +
		"\" p:Keywords=\"old\" custom:LastModifiedBy=\"Keep custom\" custom:title=\"Keep title\" custom:note=\"Line one&#xA;Line two&#x9;value\">" +
		"<alt:title><r:Alt><r:li xml:lang=\"x-default\">Old title</r:li></r:Alt></alt:title>" +
		"<p:Producer>Keep renderer</p:Producer></r:Description>" +
		"<r:Description r:about=\"urn:example:asset\" xmlns:alt=\"" + propertyNamespaces["dc"] +
		"\"><alt:title>Keep asset title</alt:title></r:Description></r:RDF></m:xmpmeta>")
	properties, err := fixtureMetadata.properties()
	if err != nil {
		t.Fatal(err)
	}
	result, err := mergeXMP(existing, properties)
	if err != nil {
		t.Fatal(err)
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(result); err != nil {
		t.Fatal(err)
	}
	descriptions := xmpRDF(doc.Root()).ChildElements()
	if len(descriptions) != 3 {
		t.Fatalf("expected two existing RDF descriptions plus metadata, got %d", len(descriptions))
	}
	document := descriptions[0]
	if document.SelectAttr("p:Keywords") != nil || document.SelectElement("alt:title") != nil ||
		document.SelectAttrValue("custom:LastModifiedBy", "") != "Keep custom" ||
		document.SelectAttrValue("custom:title", "") != "Keep title" ||
		document.SelectAttrValue("custom:note", "") != "Line one\nLine two\tvalue" ||
		!bytes.Contains(result, []byte("Line one&#xA;Line two&#x9;value")) ||
		document.SelectElement("p:Producer").Text() != "Keep renderer" ||
		descriptions[1].SelectElement("alt:title").Text() != "Keep asset title" {
		t.Fatalf("incorrect XMP merge: %s", result)
	}
}
