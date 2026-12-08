package pdf

import (
	"errors"
	"fmt"
	"strings"

	"github.com/beevik/etree"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

const (
	rdfNamespace = "http://www.w3.org/1999/02/22-rdf-syntax-ns#"
	xmpEnvelope  = "adobe:ns:meta/"
)

var propertyNamespaces = map[string]string{
	"dc":  "http://purl.org/dc/elements/1.1/",
	"pdf": "http://ns.adobe.com/pdf/1.3/",
	"xmp": "http://ns.adobe.com/xap/1.0/",
	"gdp": MetadataNamespace,
}

func setDocumentXMP(doc *model.Context, properties []metadataProperty) error {
	catalog, err := doc.Catalog()
	if err != nil {
		return err
	}
	var existing []byte
	if object, ok := catalog["Metadata"]; ok {
		stream, _, err := doc.DereferenceStreamDict(object)
		if err != nil {
			return err
		}
		if stream == nil {
			return errors.New("missing catalog metadata stream")
		}
		if err := doc.DecodeStream(stream); err != nil {
			return err
		}
		existing = stream.Content
	}
	packet, err := mergeXMP(existing, properties)
	if err != nil {
		return err
	}
	stream := types.StreamDict{Dict: types.NewDict(), Content: packet}
	stream.InsertName("Type", "Metadata")
	stream.InsertName("Subtype", "XML")
	// Keep document XMP unfiltered so general metadata readers can locate it.
	if err := stream.Encode(); err != nil {
		return err
	}
	ref, err := doc.IndRefForNewObject(stream)
	if err != nil {
		return err
	}
	catalog.Update("Metadata", *ref)
	return nil
}

func mergeXMP(existing []byte, properties []metadataProperty) ([]byte, error) {
	doc := etree.NewDocument()
	var rdf *etree.Element
	if len(existing) == 0 {
		doc.CreateProcInst("xpacket", "begin=\"\uFEFF\" id=\"W5M0MpCehiHzreSzNTczkc9d\"")
		root := doc.CreateElement("x:xmpmeta")
		root.CreateAttr("xmlns:x", xmpEnvelope)
		rdf = root.CreateElement("rdf:RDF")
		rdf.CreateAttr("xmlns:rdf", rdfNamespace)
		doc.CreateProcInst("xpacket", "end=\"w\"")
	} else {
		if err := doc.ReadFromBytes(existing); err != nil {
			return nil, fmt.Errorf("read existing XMP packet: %w", err)
		}
		rdf = xmpRDF(doc.Root())
		if rdf == nil {
			return nil, errors.New("existing XMP packet has no RDF envelope")
		}
	}
	descriptions := rdf.ChildElements()
	added := rdf.CreateElement("rdf:Description")
	added.CreateAttr("xmlns:rdf", rdfNamespace)
	added.CreateAttr("rdf:about", "")
	for _, property := range properties {
		prefix, name, _ := strings.Cut(property.xmpName, ":")
		namespace := propertyNamespaces[prefix]
		for _, description := range descriptions {
			if isDocumentDescription(description) {
				removeXMPProperty(description, namespace, name)
			}
		}
		element := added.CreateElement(property.xmpName)
		element.CreateAttr("xmlns:"+prefix, namespace)
		setXMPText(element, property.value)
	}
	doc.WriteSettings.CanonicalText = true
	doc.WriteSettings.CanonicalAttrVal = true
	return doc.WriteToBytes()
}

func xmpRDF(root *etree.Element) *etree.Element {
	if root == nil {
		return nil
	}
	if root.Tag == "RDF" && root.NamespaceURI() == rdfNamespace {
		return root
	}
	for _, child := range root.ChildElements() {
		if child.Tag == "RDF" && child.NamespaceURI() == rdfNamespace {
			return child
		}
	}
	return nil
}

func isDocumentDescription(el *etree.Element) bool {
	if el.Tag != "Description" || el.NamespaceURI() != rdfNamespace {
		return false
	}
	for _, attr := range el.Attr {
		if attr.NamespaceURI() == rdfNamespace &&
			(attr.Key == "ID" || attr.Key == "nodeID" || attr.Key == "about" && attr.Value != "") {
			return false
		}
	}
	return true
}

func removeXMPProperty(el *etree.Element, namespace, name string) {
	for _, attr := range el.Attr {
		if attr.Key == name && attr.NamespaceURI() == namespace {
			el.RemoveAttr(attr.FullKey())
			break
		}
	}
	for _, child := range el.ChildElements() {
		if child.Tag == name && child.NamespaceURI() == namespace {
			el.RemoveChild(child)
		}
	}
}

func setXMPText(el *etree.Element, text string) {
	switch el.FullTag() {
	case "dc:title", "dc:description":
		item := el.CreateElement("rdf:Alt").CreateElement("rdf:li")
		item.CreateAttr("xml:lang", "x-default")
		item.SetText(text)
	case "dc:creator":
		el.CreateElement("rdf:Seq").CreateElement("rdf:li").SetText(text)
	default:
		el.SetText(text)
	}
}
