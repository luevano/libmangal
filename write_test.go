package libmangal

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/luevano/libmangal/metadata"
	"github.com/pdfcpu/pdfcpu/pkg/api"
)

func zipNames(t *testing.T, data []byte) (*zip.Reader, []string) {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range r.File {
		names = append(names, f.Name)
	}
	return r, names
}

func TestWritePagesZIP(t *testing.T) {
	png := testPNG(t, 10, 10)
	// the content's extension wins
	pages := []PageImage{{png, ".jpg"}, {png, ".png"}}
	comicInfo := &metadata.ComicInfoXML{Title: "One", Series: "S", PageCount: 2}

	var cbz bytes.Buffer
	if err := WritePages(&cbz, FormatCBZ, pages, WriteOptions{ComicInfoXML: comicInfo, ComicInfoXMLOptions: metadata.DefaultComicInfoOptions()}); err != nil {
		t.Fatal(err)
	}
	r, names := zipNames(t, cbz.Bytes())
	if want := "0001.png 0002.png ComicInfo.xml"; strings.Join(names, " ") != want {
		t.Errorf("CBZ entries %v, want %s", names, want)
	}
	read, err := metadata.ReadComicInfoXML(bytes.NewReader(readZIPEntry(t, r.File[2])))
	if err != nil || read.Title != "One" || read.PageCount != 2 {
		t.Errorf("ComicInfo.xml: %+v, %v", read, err)
	}

	// a ZIP carries the ComicInfo.xml it's given as it is
	raw := []byte(`<ComicInfo><Title>Raw</Title><Custom>kept</Custom></ComicInfo>`)
	var zipped bytes.Buffer
	if err := WritePages(&zipped, FormatZIP, pages, WriteOptions{ComicInfoXML: comicInfo, ComicInfoXMLData: raw}); err != nil {
		t.Fatal(err)
	}
	r, names = zipNames(t, zipped.Bytes())
	if len(names) != 3 || !bytes.Equal(readZIPEntry(t, r.File[2]), raw) {
		t.Errorf("ZIP entries %v, ComicInfo.xml not kept as it is", names)
	}

	// none given, none written
	var plain bytes.Buffer
	if err := WritePages(&plain, FormatZIP, pages, WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, names = zipNames(t, plain.Bytes()); len(names) != 2 {
		t.Errorf("ZIP entries %v, want the pages only", names)
	}
}

func TestWritePagesTAR(t *testing.T) {
	pages := []PageImage{{testPNG(t, 10, 10), ".png"}, {[]byte("x"), ".jpg"}}
	for _, format := range []Format{FormatTAR, FormatTARGZ} {
		var out bytes.Buffer
		if err := WritePages(&out, format, pages, WriteOptions{FileMode: 0o600}); err != nil {
			t.Fatal(err)
		}
		var in io.Reader = &out
		if format == FormatTARGZ {
			gz, err := gzip.NewReader(in)
			if err != nil {
				t.Fatal(err)
			}
			in = gz
		}
		tr := tar.NewReader(in)
		var names []string
		for {
			h, err := tr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			if h.Mode != 0o600 {
				t.Errorf("%s: %s mode %o", format, h.Name, h.Mode)
			}
			names = append(names, h.Name)
		}
		if want := "0001.png 0002.jpg"; strings.Join(names, " ") != want {
			t.Errorf("%s entries %v, want %s", format, names, want)
		}
	}
}

func TestWritePagesEPUB(t *testing.T) {
	pages := []PageImage{{testPNG(t, 30, 40), ".png"}, {testPNG(t, 30, 40), ".png"}}
	var out bytes.Buffer
	if err := WritePages(&out, FormatEPUB, pages, WriteOptions{Title: "Ch 1", Language: "es", RightToLeft: true}); err != nil {
		t.Fatal(err)
	}
	r, names := zipNames(t, out.Bytes())
	if names[0] != "mimetype" || r.File[0].Method != zip.Store || string(readZIPEntry(t, r.File[0])) != "application/epub+zip" {
		t.Errorf("first entry %s, want a stored mimetype", names[0])
	}
	if names[1] != "META-INF/container.xml" || !strings.Contains(string(readZIPEntry(t, r.File[1])), `full-path="OEBPS/content.opf"`) {
		t.Errorf("second entry %s, want the container pointing at the package", names[1])
	}
	var opf opfPackage
	for _, f := range r.File {
		if f.Name == "OEBPS/content.opf" {
			if err := xml.Unmarshal(readZIPEntry(t, f), &opf); err != nil {
				t.Fatal(err)
			}
		}
	}
	if opf.Metadata.Title != "Ch 1" || opf.Metadata.Language != "es" || opf.Spine.Direction != "rtl" || len(opf.Spine.Refs) != 2 {
		t.Errorf("package %+v", opf)
	}
	if !strings.HasPrefix(opf.Metadata.Identifier, "urn:uuid:") {
		t.Errorf("identifier %q", opf.Metadata.Identifier)
	}

	// the title falls back to the ComicInfo's, and there must be one
	if err := WritePages(io.Discard, FormatEPUB, pages, WriteOptions{ComicInfoXML: &metadata.ComicInfoXML{Title: "T"}}); err != nil {
		t.Error(err)
	}
	if err := WritePages(io.Discard, FormatEPUB, pages, WriteOptions{}); err == nil {
		t.Error("no title: no error")
	}
}

func TestWritePagesContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, format := range []Format{FormatPDF, FormatCBZ, FormatTAR, FormatEPUB} {
		if err := WritePagesContext(ctx, io.Discard, format, testImages(1, 1), WriteOptions{Title: "t"}); !errors.Is(err, context.Canceled) {
			t.Errorf("%s: %v", format, err)
		}
	}
	if err := WritePages(io.Discard, FormatImages, nil, WriteOptions{}); err == nil {
		t.Error("FormatImages: no error")
	}
}

// entries are an archive's entries, name then content, for comparing two writes made at
// different times (the ZIP and TAR headers carry the time).
func entries(t *testing.T, format Format, data []byte) []string {
	t.Helper()
	var out []string
	switch format {
	case FormatCBZ, FormatZIP, FormatEPUB:
		r, _ := zipNames(t, data)
		for _, f := range r.File {
			out = append(out, f.Name, string(readZIPEntry(t, f)))
		}
	case FormatTAR, FormatTARGZ:
		var in io.Reader = bytes.NewReader(data)
		if format == FormatTARGZ {
			gz, err := gzip.NewReader(in)
			if err != nil {
				t.Fatal(err)
			}
			in = gz
		}
		tr := tar.NewReader(in)
		for {
			h, err := tr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			content, _ := io.ReadAll(tr)
			out = append(out, h.Name, string(content))
		}
	}
	return out
}

// countingWriter counts what's written to it.
type countingWriter struct{ n int }

func (c *countingWriter) Write(p []byte) (int, error) { c.n += len(p); return len(p), nil }

func TestPageWriter(t *testing.T) {
	png := noisePNG(t, 100, 200)
	pages := []PageImage{{png, ".png"}, {png, ".jpg"}, {noisePNG(t, 200, 100), ".png"}}
	options := WriteOptions{Title: "Ch 1", ID: "urn:x", Modified: time.Unix(1e9, 0), ComicInfoXML: &metadata.ComicInfoXML{Title: "Ch 1", PageCount: 3}}
	for _, format := range []Format{FormatCBZ, FormatZIP, FormatTAR, FormatTARGZ, FormatEPUB, FormatPDF} {
		var whole bytes.Buffer
		if err := WritePages(&whole, format, pages, options); err != nil {
			t.Fatalf("%s: %v", format, err)
		}

		var paged bytes.Buffer
		counted := &countingWriter{}
		w, err := NewPageWriter(io.MultiWriter(&paged, counted), format, options)
		if err != nil {
			t.Fatal(err)
		}
		for i, page := range pages {
			if err := w.WritePage(page); err != nil {
				t.Fatalf("%s page %d: %v", format, i+1, err)
			}
			// a PDF is written on Close; TARGZ's gzip and the ZIP's buffer hold some back
			if streams := format != FormatPDF && format != FormatTARGZ; streams && counted.n < len(page.Image)*(i+1)-8192 {
				t.Errorf("%s: %d bytes out after page %d, the pages aren't streamed", format, counted.n, i+1)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatalf("%s close: %v", format, err)
		}
		if w.Pages() != len(pages) {
			t.Errorf("%s: %d pages", format, w.Pages())
		}
		if format == FormatPDF {
			n, err := api.PageCount(context.Background(), bytes.NewReader(paged.Bytes()), nil)
			if err != nil || n != len(pages) || !bytes.Equal(paged.Bytes()[:8], whole.Bytes()[:8]) {
				t.Errorf("PDF: %d pages, %v", n, err)
			}
			continue
		}
		if got, want := entries(t, format, paged.Bytes()), entries(t, format, whole.Bytes()); !slices.Equal(got, want) || len(got) == 0 {
			t.Errorf("%s: the page writer's entries differ from WritePages'", format)
		}
		if err := w.WritePage(pages[0]); err == nil {
			t.Errorf("%s: a page after Close, no error", format)
		}
	}
}

func TestPageWriterCancelled(t *testing.T) {
	for _, format := range []Format{FormatCBZ, FormatTARGZ, FormatEPUB, FormatPDF} {
		ctx, cancel := context.WithCancel(context.Background())
		w, err := NewPageWriterContext(ctx, io.Discard, format, WriteOptions{Title: "t"})
		if err != nil {
			t.Fatal(err)
		}
		if err := w.WritePage(PageImage{testPNG(t, 2, 2), ".png"}); err != nil {
			t.Fatal(err)
		}
		cancel()
		if err := w.WritePage(PageImage{testPNG(t, 2, 2), ".png"}); !errors.Is(err, context.Canceled) {
			t.Errorf("%s page: %v", format, err)
		}
		if err := w.Close(); !errors.Is(err, context.Canceled) {
			t.Errorf("%s close: %v", format, err)
		}
	}
	if _, err := NewPageWriter(io.Discard, FormatImages, WriteOptions{}); err == nil {
		t.Error("FormatImages: no error")
	}
	if _, err := NewPageWriter(io.Discard, FormatEPUB, WriteOptions{}); err == nil {
		t.Error("an EPUB without a title: no error")
	}
}
