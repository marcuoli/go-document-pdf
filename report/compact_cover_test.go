package report

import (
	"bytes"
	"testing"
)

func TestCompactCoverUsesSameContentWithTighterStyles(t *testing.T) {
	cover := Cover{
		Subtitle: "Project summary",
		Details:  []string{"Details with <angle brackets>"},
		Metadata: []string{"Version 1"},
		CenteredLogo: &CoverLogo{
			PNG: coverPNG(t, 100, 100), TopMM: 49, MaxWidthMM: 30, MaxHeightMM: 30,
		},
	}
	ordinary, err := coverHTML("Review", cover)
	if err != nil {
		t.Fatal(err)
	}
	cover.Compact = true
	compact, err := coverHTML("Review", cover)
	if err != nil {
		t.Fatal(err)
	}
	added := []byte(portableCompactCoverStyles)
	if bytes.Contains(ordinary, added) || !bytes.Contains(compact, added) {
		t.Fatal("compact cover rules must be opt-in")
	}
	if !bytes.Equal(bytes.Replace(compact, added, nil, 1), ordinary) {
		t.Fatal("compact cover changed markup, text or images")
	}
	if !bytes.Contains(compact, []byte("Details with &lt;angle brackets&gt;")) {
		t.Fatal("compact cover details were not escaped")
	}
}
