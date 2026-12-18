package libmangal

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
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

// WritePagesContext is WritePages, stopping when ctx is done.
func WritePagesContext(ctx context.Context, out io.Writer, format Format, pages []PageImage, options WriteOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var err error
	switch format {
	case FormatPDF:
		err = writePDF(ctx, pages, out)
	case FormatCBZ, FormatZIP:
		err = writeZIP(ctx, pages, out, options)
	case FormatTAR:
		err = writeTAR(ctx, pages, out, options.FileMode)
	case FormatTARGZ:
		gzipWriter := gzip.NewWriter(out)
		if err = writeTAR(ctx, pages, gzipWriter, options.FileMode); err == nil {
			err = gzipWriter.Close()
		}
	case FormatEPUB:
		err = writeEPUB(ctx, pages, out, options)
	default:
		err = fmt.Errorf("format %s isn't a file", format)
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", format, err)
	}
	return nil
}

// pageImages are the pages' images as WritePages takes them.
func pageImages(pages []mangadata.PageWithImage) []PageImage {
	images := make([]PageImage, len(pages))
	for i, page := range pages {
		images[i] = PageImage{Image: page.Image(), Extension: page.Extension()}
	}
	return images
}

func writePDF(ctx context.Context, pages []PageImage, out io.Writer) error {
	images := make([]io.Reader, len(pages))
	for i, page := range pages {
		images[i] = bytes.NewReader(pdfImage(page.Image))
	}
	return api.ImportImages(ctx, nil, out, images, nil, nil)
}

func writeZIP(ctx context.Context, pages []PageImage, out io.Writer, options WriteOptions) error {
	zipWriter := zip.NewWriter(out)
	for i, page := range pages {
		if err := ctx.Err(); err != nil {
			return err
		}
		name, err := imageName(i, page.Image, page.Extension)
		if err != nil {
			return err
		}
		if err := writeZIPFile(zipWriter, name, page.Image); err != nil {
			return err
		}
	}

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

func writeTAR(ctx context.Context, pages []PageImage, out io.Writer, mode fs.FileMode) error {
	if mode == 0 {
		mode = 0o644
	}
	tarWriter := tar.NewWriter(out)
	for i, page := range pages {
		if err := ctx.Err(); err != nil {
			return err
		}
		name, err := imageName(i, page.Image, page.Extension)
		if err != nil {
			return err
		}
		err = tarWriter.WriteHeader(&tar.Header{
			Name:    name,
			Size:    int64(len(page.Image)),
			Mode:    int64(mode),
			ModTime: time.Now(),
		})
		if err != nil {
			return err
		}
		if _, err := tarWriter.Write(page.Image); err != nil {
			return err
		}
	}
	return tarWriter.Close()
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
