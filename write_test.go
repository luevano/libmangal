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
	"strings"
	"testing"

	"github.com/luevano/libmangal/metadata"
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
