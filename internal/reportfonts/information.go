package reportfonts

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"path/filepath"
)

// The portable renderer accepts font directories. Stage only the one licensed
// face needed for the circled i. A supplied document font may be subsetted.
//
//go:embed noto/NotoSansSymbols-Regular.ttf
var informationFace []byte

// WithInformationFont supplies an isolated directory for one render and removes
// the temporary font even when rendering fails.
func WithInformationFont(ctx context.Context, render func(string) error) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "pdf-information-*")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	if err := os.WriteFile(filepath.Join(dir, "NotoSansSymbols-Regular.ttf"), informationFace, 0600); err != nil {
		return err
	}
	return render(dir)
}
