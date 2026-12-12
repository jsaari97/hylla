package kobo

import (
	"archive/zip"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/jsaari97/hylla/internal/metadata/epub"
	"github.com/pgaskin/kepubify/v4/kepub"
)

const kepubSuffix = ".kepub.epub"

// Report library filenames so the shelf matches both old EPUBs and KEPUBs.
func libraryName(name string) string {
	if base, ok := strings.CutSuffix(name, kepubSuffix); ok {
		return base + ".epub"
	}
	return name
}

// Convert before writing to USB so the space check uses the final size.
func convertEPUB(ctx context.Context, src *os.File, size int64, dst *os.File) error {
	if err := epub.Validate(ctx, src, size); err != nil {
		return err
	}
	archive, err := zip.NewReader(src, size)
	if err != nil {
		return err
	}
	if err := kepub.NewConverter().Convert(ctx, dst, archive); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := dst.Seek(0, 0); err != nil {
		return fmt.Errorf("rewind KEPUB: %w", err)
	}
	return nil
}
