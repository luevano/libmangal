package libmangal

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"time"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/pdfcpu/pdfcpu/pkg/api"
)

// PageImage is a page's image as a caller who already has it gives it to WritePages.
type PageImage struct {
	// Image is the encoded image (JPEG, PNG, GIF, WebP...).
	Image []byte

	// Extension is the image's extension with the leading dot (".jpg"). A page's name in
	// the chapter takes its content's extension when it's an image format libmangal sniffs.
	Extension string
}

// WriteOptions is what WritePages writes in a chapter besides its pages.
type WriteOptions struct {
	// ComicInfoXML is the chapter's metadata, nil for none. CBZ and ZIP carry it as
	// ComicInfo.xml, EPUB in its package document; PDF, TAR and TARGZ carry none.
	ComicInfoXML *metadata.ComicInfoXML

	// ComicInfoXMLOptions marshal ComicInfoXML, and give EPUB its language and date.
	ComicInfoXMLOptions metadata.ComicInfoXMLOptions

	// ComicInfoXMLData, if set, is the ComicInfo.xml CBZ and ZIP carry as it is in place
	// of ComicInfoXML marshalled (a file's own, kept byte for byte). EPUB still takes its
	// metadata from ComicInfoXML.
	ComicInfoXMLData []byte

	// Title is the EPUB's title, ComicInfoXML's when empty. EPUB needs one.
	Title string

	// Language is the EPUB's language (BCP 47). When empty: ComicInfoXMLOptions.LanguageISO,
	// else ComicInfoXML's, else "und".
	Language string

	// RightToLeft is the EPUB's page progression.
	RightToLeft bool

	// ID is the EPUB's unique identifier (a URN). When empty it's a urn:uuid of the
	// pages' contents.
	ID string

	// Modified is the EPUB's last modification, now when zero.
	Modified time.Time

	// FileMode is the mode of TAR and TARGZ entries, 0o644 when 0.
	FileMode fs.FileMode
}

// WritePages writes pages to out as a chapter file in format (any but FormatImages, a
// directory), in their order.
func WritePages(out io.Writer, format Format, pages []PageImage, options WriteOptions) error {
	return WritePagesContext(context.Background(), out, format, pages, options)
}

// WritePagesContext is WritePages, stopping when ctx is done. It writes through a
// PageWriter, so its output is the same as one's given the same pages.
func WritePagesContext(ctx context.Context, out io.Writer, format Format, pages []PageImage, options WriteOptions) error {
	w, err := NewPageWriterContext(ctx, out, format, options)
	if err != nil {
		return err
	}
	for _, page := range pages {
		if err := w.WritePage(page); err != nil {
			_ = w.Close()
			return err
		}
	}
	return w.Close()
}

// PageWriter writes a chapter file page by page, so a caller making pages one at a time
// never holds them all: CBZ, ZIP, TAR and TARGZ write each page as it comes, EPUB too (its
// package document on Close). PDF can't be written in parts (pdfcpu builds the whole
// document in memory), so a PDF PageWriter keeps the pages and writes them on Close.
type PageWriter struct {
	ctx    context.Context
	format Format
	err    error
	done   bool
	count  int
	page   func(i int, page PageImage) error
	close  func() error
}

// NewPageWriter starts a chapter file in format (any but FormatImages) on out. Write the
// pages with WritePage, in their order, then Close.
func NewPageWriter(out io.Writer, format Format, options WriteOptions) (*PageWriter, error) {
	return NewPageWriterContext(context.Background(), out, format, options)
}

// NewPageWriterContext is NewPageWriter, the writer stopping when ctx is done.
func NewPageWriterContext(ctx context.Context, out io.Writer, format Format, options WriteOptions) (*PageWriter, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	w := &PageWriter{ctx: ctx, format: format}
	var err error
	switch format {
	case FormatPDF:
		w.page, w.close = pdfWriter(ctx, out)
	case FormatCBZ, FormatZIP:
		w.page, w.close = zipPageWriter(out, options)
	case FormatTAR:
		w.page, w.close = tarWriter(out, options.FileMode)
	case FormatTARGZ:
		gzipWriter := gzip.NewWriter(out)
		page, closeTAR := tarWriter(gzipWriter, options.FileMode)
		w.page, w.close = page, func() error {
			if err := closeTAR(); err != nil {
				return err
			}
			return gzipWriter.Close()
		}
	case FormatEPUB:
		w.page, w.close, err = epubWriter(out, options)
	default:
		err = fmt.Errorf("format %s isn't a file", format)
	}
	if err != nil {
		return nil, w.wrap(err)
	}
	return w, nil
}

func (w *PageWriter) wrap(err error) error {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return fmt.Errorf("write %s: %w", w.format, err)
}

// WritePage writes the next page. After an error (ctx done included) the writer is done:
// every later call returns it.
func (w *PageWriter) WritePage(page PageImage) error {
	if w.err != nil {
		return w.err
	}
	if w.done {
		return fmt.Errorf("write %s: page after Close", w.format)
	}
	if err := w.ctx.Err(); err != nil {
		w.err = err
		return err
	}
	if err := w.page(w.count, page); err != nil {
		w.err = w.wrap(err)
		return w.err
	}
	w.count++
	return nil
}

// Pages is how many pages were written.
func (w *PageWriter) Pages() int { return w.count }

// Close finishes the file (ComicInfo.xml, the ZIP's directory, the EPUB's package
// document, the PDF). After an error it finishes nothing and returns that error; out
// then holds a partial file the caller drops. It doesn't close out.
func (w *PageWriter) Close() error {
	if w.err != nil || w.done {
		return w.err
	}
	w.done = true
	if err := w.ctx.Err(); err != nil {
		w.err = err
		return err
	}
	w.err = w.wrap(w.close())
	return w.err
}

// pdfWriter keeps the pages (as pdfcpu takes them) and imports them all on close.
func pdfWriter(ctx context.Context, out io.Writer) (func(int, PageImage) error, func() error) {
	var images []io.Reader
	page := func(_ int, p PageImage) error {
		images = append(images, bytes.NewReader(pdfImage(p.Image)))
		return nil
	}
	return page, func() error {
		err := api.ImportImages(ctx, nil, out, images, nil, nil)
		images = nil
		return err
	}
}

func zipPageWriter(out io.Writer, options WriteOptions) (func(int, PageImage) error, func() error) {
	zipWriter := zip.NewWriter(out)
	page := func(i int, p PageImage) error {
		name, err := imageName(i, p.Image, p.Extension)
		if err != nil {
			return err
		}
		return writeZIPFile(zipWriter, name, p.Image)
	}
	return page, func() error {
		comicInfo := options.ComicInfoXMLData
		if comicInfo == nil && options.ComicInfoXML != nil {
			var err error
			if comicInfo, err = options.ComicInfoXML.Marshal(options.ComicInfoXMLOptions); err != nil {
				return err
			}
		}
		if comicInfo != nil {
			if err := writeZIPFile(zipWriter, metadata.FilenameComicInfoXML, comicInfo); err != nil {
				return err
			}
		}
		// closing writes the central directory
		return zipWriter.Close()
	}
}

func tarWriter(out io.Writer, mode fs.FileMode) (func(int, PageImage) error, func() error) {
	if mode == 0 {
		mode = 0o644
	}
	tw := tar.NewWriter(out)
	page := func(i int, p PageImage) error {
		name, err := imageName(i, p.Image, p.Extension)
		if err != nil {
			return err
		}
		err = tw.WriteHeader(&tar.Header{
			Name:    name,
			Size:    int64(len(p.Image)),
			Mode:    int64(mode),
			ModTime: time.Now(),
		})
		if err != nil {
			return err
		}
		_, err = tw.Write(p.Image)
		return err
	}
	return page, tw.Close
}

func writeZIPFile(zipWriter *zip.Writer, name string, data []byte) error {
	writer, err := zipWriter.CreateHeader(&zip.FileHeader{
		Name:     name,
		Method:   zip.Store,
		Modified: time.Now(),
	})
	if err != nil {
		return err
	}
	_, err = writer.Write(data)
	return err
}

// pageImages are the pages' images as WritePages takes them.
func pageImages(pages []mangadata.PageWithImage) []PageImage {
	images := make([]PageImage, len(pages))
	for i, page := range pages {
		images[i] = PageImage{Image: page.Image(), Extension: page.Extension()}
	}
	return images
}
