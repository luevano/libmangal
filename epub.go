package libmangal

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"encoding/xml"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"io"
	"strconv"
	"strings"
	"time"

	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"

	"github.com/luevano/libmangal/mangadata"
)

// epubMediaTypes are the EPUB 3.3 core image media types, by image.DecodeConfig's format name.
var epubMediaTypes = map[string]string{
	"jpeg": "image/jpeg",
	"png":  "image/png",
	"gif":  "image/gif",
	"webp": "image/webp",
}

// epubWriter writes FormatEPUB, a fixed-layout EPUB 3, one page per image: the mimetype and
// container first, each page's image and XHTML as they come, the package document and the
// navigation on close.
func epubWriter(out io.Writer, book WriteOptions) (func(int, PageImage) error, func() error, error) {
	if book.Title == "" && book.ComicInfoXML != nil {
		book.Title = book.ComicInfoXML.Title
	}
	if book.Title == "" {
		return nil, nil, errors.New("an epub needs a title")
	}
	if book.Modified.IsZero() {
		book.Modified = time.Now()
	}

	zipWriter := zip.NewWriter(out)
	// the mimetype must be first, stored, without extra fields or data descriptor
	if err := writeZIPRaw(zipWriter, "mimetype", []byte("application/epub+zip")); err != nil {
		return nil, nil, err
	}
	if err := writeZIPDeflated(zipWriter, "META-INF/container.xml", []byte(epubContainerXML)); err != nil {
		return nil, nil, err
	}

	type epubPage struct{ name, mediaType string }
	var epubPages []epubPage
	// the pages' contents' sum is the identifier of a book with no other identity
	contentSum := sha1.New()
	page := func(i int, p PageImage) error {
		name, err := imageName(i, p.Image, p.Extension)
		if err != nil {
			return err
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(p.Image))
		if err != nil {
			return fmt.Errorf("page %d: %w", i+1, err)
		}
		mediaType, ok := epubMediaTypes[format]
		if !ok {
			return fmt.Errorf("page %d: %s images aren't supported by EPUB", i+1, format)
		}
		contentSum.Write(p.Image)
		if err := writeZIPFile(zipWriter, "OEBPS/images/"+name, p.Image); err != nil {
			return err
		}
		xhtml := fmt.Sprintf(xml.Header+`<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml">
<head>
<title>%d</title>
<meta name="viewport" content="width=%d, height=%d"/>
<style>html,body{margin:0;padding:0}img{display:block;width:100%%;height:100%%}</style>
</head>
<body><img src="../images/%s" alt=""/></body>
</html>
`, i+1, cfg.Width, cfg.Height, name)
		if err := writeZIPDeflated(zipWriter, fmt.Sprintf("OEBPS/pages/%04d.xhtml", i+1), []byte(xhtml)); err != nil {
			return err
		}
		epubPages = append(epubPages, epubPage{name: name, mediaType: mediaType})
		return nil
	}

	closeBook := func() error {
		if book.ID == "" {
			book.ID = urnUUID(contentSum.Sum(nil))
		}
		var opf bytes.Buffer
		opf.WriteString(xml.Header)
		opf.WriteString(`<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid" xml:lang="` + xmlEscape(epubLanguage(book)) + `">` + "\n")
		opf.WriteString(`  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">` + "\n")
		writeEPUBMetadata(&opf, book)
		opf.WriteString("    <meta property=\"rendition:layout\">pre-paginated</meta>\n")
		opf.WriteString("    <meta property=\"rendition:spread\">landscape</meta>\n")
		opf.WriteString("    <meta property=\"rendition:orientation\">auto</meta>\n")
		opf.WriteString("  </metadata>\n  <manifest>\n")
		opf.WriteString(`    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>` + "\n")
		for i, page := range epubPages {
			cover := ""
			if i == 0 {
				cover = ` properties="cover-image"`
			}
			fmt.Fprintf(&opf, `    <item id="p%04d" href="pages/%04d.xhtml" media-type="application/xhtml+xml"/>`+"\n", i+1, i+1)
			fmt.Fprintf(&opf, `    <item id="i%04d" href="images/%s" media-type="%s"%s/>`+"\n", i+1, page.name, page.mediaType, cover)
		}
		opf.WriteString("  </manifest>\n")
		if book.RightToLeft {
			opf.WriteString(`  <spine page-progression-direction="rtl">` + "\n")
		} else {
			opf.WriteString("  <spine>\n")
		}
		for i := range epubPages {
			fmt.Fprintf(&opf, `    <itemref idref="p%04d"/>`+"\n", i+1)
		}
		opf.WriteString("  </spine>\n</package>\n")
		if err := writeZIPDeflated(zipWriter, "OEBPS/content.opf", opf.Bytes()); err != nil {
			return err
		}

		nav := fmt.Sprintf(xml.Header+`<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">
<head><title>%[1]s</title></head>
<body><nav epub:type="toc"><ol><li><a href="pages/0001.xhtml">%[1]s</a></li></ol></nav></body>
</html>
`, xmlEscape(book.Title))
		if err := writeZIPDeflated(zipWriter, "OEBPS/nav.xhtml", []byte(nav)); err != nil {
			return err
		}
		return zipWriter.Close()
	}
	return page, closeBook, nil
}

const epubContainerXML = xml.Header + `<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>
`

func epubLanguage(b WriteOptions) string {
	switch {
	case b.Language != "":
		return b.Language
	case b.ComicInfoXMLOptions.LanguageISO != "":
		return b.ComicInfoXMLOptions.LanguageISO
	case b.ComicInfoXML != nil && b.ComicInfoXML.LanguageISO != "":
		return b.ComicInfoXML.LanguageISO
	default:
		return "und"
	}
}

func writeEPUBMetadata(w *bytes.Buffer, b WriteOptions) {
	element := func(name, value string) {
		if value != "" {
			fmt.Fprintf(w, "    <%s>%s</%s>\n", name, xmlEscape(value), name)
		}
	}
	fmt.Fprintf(w, "    <dc:identifier id=\"uid\">%s</dc:identifier>\n", xmlEscape(b.ID))
	element("dc:title", b.Title)
	element("dc:language", epubLanguage(b))
	fmt.Fprintf(w, "    <meta property=\"dcterms:modified\">%s</meta>\n", b.Modified.UTC().Format("2006-01-02T15:04:05Z"))

	ci := b.ComicInfoXML
	if ci == nil {
		return
	}
	seen := map[string]bool{}
	for _, creator := range append(append([]string{}, ci.Writers...), ci.Pencillers...) {
		if !seen[creator] {
			seen[creator] = true
			element("dc:creator", creator)
		}
	}
	for _, translator := range ci.Translators {
		element("dc:contributor", translator)
	}
	element("dc:publisher", ci.Publisher)
	element("dc:description", ci.Summary)
	for _, genre := range ci.Genres {
		element("dc:subject", genre)
	}
	element("dc:source", ci.Web)
	element("dc:date", epubDate(b))
	if ci.Series != "" {
		fmt.Fprintf(w, "    <meta property=\"belongs-to-collection\" id=\"series\">%s</meta>\n", xmlEscape(ci.Series))
		w.WriteString("    <meta refines=\"#series\" property=\"collection-type\">series</meta>\n")
		if ci.Number > 0 {
			fmt.Fprintf(w, "    <meta refines=\"#series\" property=\"group-position\">%s</meta>\n", strconv.FormatFloat(float64(ci.Number), 'f', -1, 32))
		}
	}
}

// epubDate is the chapter's date as YYYY[-MM[-DD]], following ComicInfoXMLOptions' AddDate/AlternativeDate.
func epubDate(b WriteOptions) string {
	if !b.ComicInfoXMLOptions.AddDate {
		return ""
	}
	year, month, day := b.ComicInfoXML.Year, b.ComicInfoXML.Month, b.ComicInfoXML.Day
	if alt := b.ComicInfoXMLOptions.AlternativeDate; alt != nil {
		year, month, day = alt.Year, alt.Month, alt.Day
	}
	switch {
	case year <= 0:
		return ""
	case month <= 0:
		return fmt.Sprintf("%04d", year)
	case day <= 0:
		return fmt.Sprintf("%04d-%02d", year, month)
	default:
		return fmt.Sprintf("%04d-%02d-%02d", year, month, day)
	}
}

// epubID is a name-based urn:uuid (RFC 9562 v5 layout) of the chapter, the same on every download.
func epubID(provider ProviderInfo, chapter mangadata.Chapter) string {
	manga := chapter.Volume().Manga().Info()
	info := chapter.Info()
	sum := sha1.Sum([]byte(strings.Join([]string{provider.ID, manga.ID, info.URL, strconv.FormatFloat(float64(info.Number), 'f', -1, 32), info.Title}, "\x00")))
	return urnUUID(sum[:])
}

// urnUUID is a SHA-1 sum as a urn:uuid in the RFC 9562 v5 layout.
func urnUUID(sum []byte) string {
	sum[6] = sum[6]&0x0f | 0x50
	sum[8] = sum[8]&0x3f | 0x80
	return fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}

func xmlEscape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// writeZIPRaw writes a stored entry with its sizes and CRC in the local header (no data
// descriptor) and no extra fields.
func writeZIPRaw(zipWriter *zip.Writer, name string, data []byte) error {
	writer, err := zipWriter.CreateRaw(&zip.FileHeader{
		Name:               name,
		Method:             zip.Store,
		CRC32:              crc32.ChecksumIEEE(data),
		CompressedSize64:   uint64(len(data)),
		UncompressedSize64: uint64(len(data)),
	})
	if err != nil {
		return err
	}
	_, err = writer.Write(data)
	return err
}

func writeZIPDeflated(zipWriter *zip.Writer, name string, data []byte) error {
	writer, err := zipWriter.CreateHeader(&zip.FileHeader{
		Name:     name,
		Method:   zip.Deflate,
		Modified: time.Now(),
	})
	if err != nil {
		return err
	}
	_, err = writer.Write(data)
	return err
}
