package libmangal

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gen2brain/avif"
	"github.com/luevano/libmangal/mangadata"
	"github.com/pdfcpu/pdfcpu/pkg/api"
)

func testPages(n, size int) []mangadata.PageWithImage {
	chapter := newFakeChapter(nil, n)
	pages := make([]mangadata.PageWithImage, n)
	for i := range pages {
		pages[i] = &pageWithImage{Page: &fakePage{chapter: chapter, n: i + 1}, image: bytes.Repeat([]byte{'x'}, size)}
	}
	return pages
}

func testImages(n, size int) []PageImage {
	images := make([]PageImage, n)
	for i := range images {
		images[i] = PageImage{Image: bytes.Repeat([]byte{'x'}, size), Extension: ".jpg"}
	}
	return images
}

func TestWriteArchivesReturnWriteErrors(t *testing.T) {
	// bigger than the archive writers' buffers so the page write itself fails
	pages := testImages(2, 64<<10)
	for _, format := range []Format{FormatCBZ, FormatZIP, FormatTAR, FormatTARGZ} {
		if err := WritePages(errWriter{}, format, pages, WriteOptions{}); !errors.Is(err, errWrite) {
			t.Errorf("%s: got %v, want %v", format, err, errWrite)
		}
	}
}

func TestWriteArchivesReturnCloseErrors(t *testing.T) {
	// small enough to stay buffered until the writers are closed
	pages := testImages(1, 10)
	for _, format := range []Format{FormatCBZ, FormatZIP, FormatTARGZ} {
		if err := WritePages(errWriter{}, format, pages, WriteOptions{}); !errors.Is(err, errWrite) {
			t.Errorf("%s: got %v, want %v", format, err, errWrite)
		}
	}
}

func TestMangaImageReferer(t *testing.T) {
	var referer string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		referer = r.Header.Get("Referer")
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("image"))
	}))
	defer server.Close()
	c := newTestClient(t)

	// cover from the metadata (e.g. AniList): the manga page isn't its referer
	meta := validMeta()
	meta.CoverImage = server.URL + "/meta.jpg"
	manga := newFakeChapter(meta, 1).volume.manga
	if err := c.downloadMangaImage(context.Background(), manga, mangaImageCover, io.Discard); err != nil {
		t.Fatal(err)
	}
	if referer != "" {
		t.Errorf("metadata cover sent referer %q, want none", referer)
	}

	// cover from the provider
	manga.info.Cover = server.URL + "/provider.jpg"
	if err := c.downloadMangaImage(context.Background(), manga, mangaImageCover, io.Discard); err != nil {
		t.Fatal(err)
	}
	// only the origin, like a browser (2xstorage.com refuses the manga page as referer)
	manga.info.URL = "https://site.example/manga/berserk?x=1"
	if err := c.downloadMangaImage(context.Background(), manga, mangaImageCover, io.Discard); err != nil {
		t.Fatal(err)
	}
	if want := "https://site.example/"; referer != want {
		t.Errorf("provider cover sent referer %q, want %q", referer, want)
	}
}

func TestWritePDF(t *testing.T) {
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewGray(image.Rect(0, 0, 20, 30))); err != nil {
		t.Fatal(err)
	}
	pages := []PageImage{{img.Bytes(), ".png"}, {img.Bytes(), ".png"}, {img.Bytes(), ".png"}}

	var out bytes.Buffer
	if err := WritePagesContext(context.Background(), &out, FormatPDF, pages, WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	n, err := api.PageCount(context.Background(), bytes.NewReader(out.Bytes()), nil)
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("%d pages, want 3", n)
	}
}

// pdfcpu takes no GIF or AVIF: they go in as PNGs, a GIF's first frame.
func TestWritePDFGIFAndAVIF(t *testing.T) {
	frame := image.NewPaletted(image.Rect(0, 0, 20, 30), color.Palette{color.Black, color.White})
	var gifData bytes.Buffer
	if err := gif.EncodeAll(&gifData, &gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{10, 10}}); err != nil {
		t.Fatal(err)
	}
	var avifData bytes.Buffer
	if err := avif.Encode(&avifData, image.NewGray(image.Rect(0, 0, 20, 30))); err != nil {
		t.Fatal(err)
	}
	if !isAVIF(avifData.Bytes()) {
		t.Fatalf("not sniffed as AVIF: % x", avifData.Bytes()[:12])
	}
	images := [][]byte{gifData.Bytes(), avifData.Bytes()}
	for _, data := range images {
		cfg, err := png.DecodeConfig(bytes.NewReader(pdfImage(data)))
		if err != nil || cfg.Width != 20 || cfg.Height != 30 {
			t.Errorf("%s: %+v, %v", http.DetectContentType(data), cfg, err)
		}
	}

	pages := []PageImage{{images[0], ".gif"}, {images[1], ".avif"}}
	var out bytes.Buffer
	if err := WritePages(&out, FormatPDF, pages, WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	if n, err := api.PageCount(context.Background(), bytes.NewReader(out.Bytes()), nil); err != nil || n != 2 {
		t.Errorf("%d pages, %v", n, err)
	}
}
