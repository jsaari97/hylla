package main

import (
	"archive/zip"
	"context"
	"io"
	"os"

	"github.com/jsaari97/hylla/internal/kobo"
	"github.com/jsaari97/hylla/internal/kobo/wifi"
)

// Generate a small EPUB and use the desktop USB conversion path.
func sampleBook() ([]byte, error) {
	src, err := os.CreateTemp("", "hylla-*.epub")
	if err != nil {
		return nil, err
	}
	defer os.Remove(src.Name())
	defer src.Close()
	w := zip.NewWriter(src)
	for _, file := range []struct{ name, data string }{
		{"mimetype", "application/epub+zip"},
		{"META-INF/container.xml", `<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container" version="1.0">
 <rootfiles><rootfile full-path="book.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`},
		{"book.opf", `<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="id">
 <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
 <dc:identifier id="id">urn:uuid:` + wifi.SampleID + `</dc:identifier>
 <dc:title>Hylla Transfer 2.1</dc:title><dc:creator>Hylla</dc:creator><dc:language>en</dc:language>
 <meta property="dcterms:modified">2026-01-01T00:00:00Z</meta></metadata>
 <manifest>
 <item id="nav" href="nav.xhtml" properties="nav" media-type="application/xhtml+xml"/>
 <item id="page" href="page.xhtml" media-type="application/xhtml+xml"/></manifest>
 <spine><itemref idref="page"/></spine></package>`},
		{"nav.xhtml", `<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>Contents</title></head>
 <body><nav epub:type="toc"><ol><li><a href="page.xhtml">Test page</a></li></ol></nav></body></html>`},
		{"page.xhtml", `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Test page</title></head>
 <body><h1>Hylla Transfer 2.1</h1><p>The reader opened the test book.</p></body></html>`},
	} {
		entry, err := w.CreateHeader(&zip.FileHeader{Name: file.name, Method: zip.Store})
		if err != nil {
			return nil, err
		}
		if _, err := io.WriteString(entry, file.data); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	stat, err := src.Stat()
	if err != nil {
		return nil, err
	}
	dst, err := os.CreateTemp("", "hylla-*.kepub.epub")
	if err != nil {
		return nil, err
	}
	defer os.Remove(dst.Name())
	defer dst.Close()
	if err := kobo.ConvertEPUB(context.Background(), src, stat.Size(), dst); err != nil {
		return nil, err
	}
	return io.ReadAll(dst)
}
