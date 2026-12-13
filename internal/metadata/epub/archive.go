package epub

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strings"
)

func openArchive(ctx context.Context, file io.ReaderAt, size int64) (*zip.Reader, map[string]*zip.File, error) {
	if err := checkDirectory(ctx, file, size); err != nil {
		return nil, nil, err
	}
	archive, err := zip.NewReader(file, size)
	if err != nil {
		return nil, nil, fmt.Errorf("open EPUB archive: %w", err)
	}
	if len(archive.File) == 0 || len(archive.File) > MaxEntries {
		return nil, nil, fmt.Errorf("EPUB must contain between 1 and %d entries", MaxEntries)
	}
	entries := make(map[string]*zip.File, len(archive.File))
	var total uint64
	for _, entry := range archive.File {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		name := strings.TrimSuffix(entry.Name, "/")
		if name == "" || path.IsAbs(name) || path.Clean(name) != name || strings.HasPrefix(name, "../") || strings.Contains(name, `\`) {
			return nil, nil, fmt.Errorf("invalid EPUB entry path")
		}
		if _, exists := entries[entry.Name]; exists {
			return nil, nil, fmt.Errorf("duplicate EPUB entry %q", entry.Name)
		}
		entries[entry.Name] = entry
		if entry.UncompressedSize64 > MaxEntryBytes {
			return nil, nil, fmt.Errorf("EPUB entry exceeds %d bytes", MaxEntryBytes)
		}
		total += entry.UncompressedSize64
		if total > MaxArchiveBytes {
			return nil, nil, fmt.Errorf("EPUB exceeds %d uncompressed bytes", MaxArchiveBytes)
		}
	}
	return archive, entries, nil
}

func packageDocumentPath(entries map[string]*zip.File) (string, error) {
	var container struct {
		XMLName   xml.Name `xml:"urn:oasis:names:tc:opendocument:xmlns:container container"`
		Rootfiles []struct {
			Path      string `xml:"full-path,attr"`
			MediaType string `xml:"media-type,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := decodeXML(entries["META-INF/container.xml"], &container); err != nil {
		return "", fmt.Errorf("read EPUB container: %w", err)
	}
	for _, root := range container.Rootfiles {
		if root.MediaType == "application/oebps-package+xml" {
			return root.Path, nil
		}
	}
	return "", fmt.Errorf("EPUB container has no package document")
}
