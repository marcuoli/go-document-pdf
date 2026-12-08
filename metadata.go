package pdf

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/marcuoli/go-document-docx/publication"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// Metadata supplies document properties to either renderer at publication time.
// Empty strings and zero times leave the corresponding properties untouched.
// Timestamps are written in UTC at whole-second precision in Info and XMP.
// LastModifiedBy is an XMP property in MetadataNamespace. Creator and Producer
// remain the renderer's properties.
type Metadata struct {
	Title          string
	Author         string
	Subject        string
	Keywords       string
	LastModifiedBy string
	Created        time.Time
	Modified       time.Time
}

// MetadataNamespace identifies the XMP schema containing LastModifiedBy.
const MetadataNamespace = "https://marcuoli.github.io/go-document-pdf/ns/metadata/1.0/"

type metadataProperty struct {
	infoKey string
	xmpName string
	value   string
	date    time.Time
}

func (m Metadata) properties() ([]metadataProperty, error) {
	var properties []metadataProperty
	for _, p := range []metadataProperty{
		{infoKey: "Title", xmpName: "dc:title", value: m.Title},
		{infoKey: "Author", xmpName: "dc:creator", value: m.Author},
		{infoKey: "Subject", xmpName: "dc:description", value: m.Subject},
		{infoKey: "Keywords", xmpName: "pdf:Keywords", value: m.Keywords},
		{xmpName: "gdp:LastModifiedBy", value: m.LastModifiedBy},
		{infoKey: "CreationDate", xmpName: "xmp:CreateDate", date: m.Created},
		{infoKey: "ModDate", xmpName: "xmp:ModifyDate", date: m.Modified},
	} {
		if !p.date.IsZero() {
			utc := p.date.UTC()
			if utc.Year() < 1 || utc.Year() > 9999 {
				return nil, fmt.Errorf("PDF metadata %s year must be between 1 and 9999", p.xmpName)
			}
			p.value = utc.Format(time.RFC3339)
		}
		if p.value == "" {
			continue
		}
		if !utf8.ValidString(p.value) || strings.ContainsFunc(p.value, invalidXMLCharacter) {
			return nil, fmt.Errorf("PDF metadata %s must be valid XML text", p.xmpName)
		}
		properties = append(properties, p)
	}
	return properties, nil
}

func invalidXMLCharacter(r rune) bool {
	return r < ' ' && r != '\t' && r != '\n' && r != '\r' || r == '\uFFFE' || r == '\uFFFF'
}

type metadataSource struct {
	source     publication.Source
	directory  string
	properties []metadataProperty
}

func (s metadataSource) Write(ctx context.Context, output io.Writer) (returnedErr error) {
	// The renderer's temporary output is seekable so the PDF parser can load its
	// object graph without retaining an additional copy of all rendered bytes.
	input, err := os.CreateTemp(s.directory, ".pdf-metadata-*.pdf")
	if err != nil {
		return err
	}
	defer func() { returnedErr = errors.Join(returnedErr, input.Close(), os.Remove(input.Name())) }()
	if err := s.source.Write(ctx, input); err != nil {
		return err
	}
	if _, err := input.Seek(0, io.SeekStart); err != nil {
		return err
	}
	conf := model.NewStatelessConfiguration()
	conf.PreserveInfoDict = true
	conf.Offline = true
	doc, err := api.ReadAndValidate(ctx, input, conf)
	if err != nil {
		return fmt.Errorf("read rendered PDF for metadata: %w", err)
	}
	if doc.Encrypt != nil || doc.SignatureExist || doc.AppendOnly || len(doc.Signatures) > 0 {
		return errors.New("PDF metadata is supported on unsigned, unencrypted renderer output")
	}
	if err := setDocumentInfo(doc, s.properties); err != nil {
		return fmt.Errorf("set PDF Info: %w", err)
	}
	if err := setDocumentXMP(doc, s.properties); err != nil {
		return fmt.Errorf("set PDF XMP: %w", err)
	}
	// A fresh file drops the superseded Info and XMP values. An incremental
	// revision would still expose those original properties in the old bytes.
	if err := api.WriteContext(ctx, doc, output); err != nil {
		return fmt.Errorf("write PDF with metadata: %w", err)
	}
	return nil
}

func setDocumentInfo(doc *model.Context, properties []metadataProperty) error {
	info := types.NewDict()
	if doc.Info != nil {
		var err error
		info, err = doc.DereferenceDict(*doc.Info)
		if err != nil {
			return err
		}
		if info == nil {
			return errors.New("missing document information dictionary")
		}
	} else {
		var err error
		doc.Info, err = doc.IndRefForNewObject(info)
		if err != nil {
			return err
		}
	}
	for _, property := range properties {
		if property.infoKey == "" {
			continue
		}
		if property.date.IsZero() {
			encoded := hex.EncodeToString([]byte(types.EncodeUTF16String(property.value)))
			info.Update(property.infoKey, types.HexLiteral(encoded))
		} else {
			info.Update(property.infoKey, types.StringLiteral(property.date.UTC().Format("D:20060102150405Z")))
		}
	}
	return nil
}
