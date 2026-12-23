package reportfonts

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestInformationFontRemovedOnFailure(t *testing.T) {
	var path string
	failure := errors.New("render failed")
	err := WithInformationFont(t.Context(), func(dir string) error {
		path = dir
		info, err := os.Stat(filepath.Join(dir, "NotoSansSymbols-Regular.ttf"))
		if err != nil || info.Size() == 0 {
			t.Fatalf("missing font: %v", err)
		}
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("lost render error: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("font directory survived: %v", err)
	}
}
