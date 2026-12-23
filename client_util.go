package libmangal

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
)

type mangaImage string

// maxMangaImageSize caps cover and banner downloads.
const maxMangaImageSize = 20 << 20

// pageExtension is what a page extension must look like: it ends up in file paths and
// archive entry names, so anything else could escape the chapter.
var pageExtension = regexp.MustCompile(`^\.[A-Za-z0-9]{1,8}$`)

// pageName is the file (or archive entry) name of the i-th page (0-based), with the
// extension of what its image really is once it has one: sites answer WebP under a .jpg url.
func pageName(i int, page mangadata.Page) (string, error) {
	var image []byte
	if p, ok := page.(mangadata.PageWithImage); ok {
		image = p.Image()
	}
	return imageName(i, image, page.Extension())
}

// imageName is pageName of an image and its extension.
func imageName(i int, image []byte, ext string) (string, error) {
	if !pageExtension.MatchString(ext) {
		return "", fmt.Errorf("page %d: invalid extension %q", i+1, ext)
	}
	return fmt.Sprintf("%04d%s", i+1, contentExtension(image, ext)), nil
}

// contentExtension is the extension of the image's content, ext if that's what it already
// says or the content isn't one of the formats http sniffs, or AVIF.
func contentExtension(image []byte, ext string) string {
	var want string
	switch http.DetectContentType(image) {
	case "image/jpeg":
		if strings.EqualFold(ext, ".jpeg") {
			return ext
		}
		want = ".jpg"
	case "image/png":
		want = ".png"
	case "image/gif":
		want = ".gif"
	case "image/webp":
		want = ".webp"
	case "image/bmp":
		want = ".bmp"
	default:
		if !isAVIF(image) {
			return ext
		}
		want = ".avif"
	}
	if strings.EqualFold(ext, want) {
		return ext
	}
	return want
}

// checkPageNames fails if any page has an invalid extension.
func checkPageNames[P mangadata.Page](pages []P) error {
	for i, page := range pages {
		if _, err := pageName(i, page); err != nil {
			return err
		}
	}
	return nil
}

const (
	mangaImageCover  mangaImage = "cover"
	mangaImageBanner mangaImage = "banner"
)

var _ mangadata.PageWithImage = (*pageWithImage)(nil)

// pageWithImage is a mangadata.PageWithImage implementation.
type pageWithImage struct {
	mangadata.Page
	image []byte
}

// Image gets the image contents.
//
// Implementation should not make any external requests.
// Should only be exposed if the Page already contains image contents.
func (p *pageWithImage) Image() []byte {
	return p.image
}

// SetImage sets the image contents. This is used by DownloadOptions.ImageTransformer.
func (p *pageWithImage) SetImage(newImage []byte) {
	p.image = newImage
}

// getComicInfoXML gets the ComicInfoXML for the chapter.
//
// It tries to check if chapter implements ChapterWithComicInfoXML
// in case of failure it will use the provided metadata.
//
// The metadata that it uses as fallback could be set by the provider,
// by the client or by libmangal (when no metadata is found it searches for it).
func (c *Client) getComicInfoXML(
	mangaChapter mangadata.Chapter,
	metaChapter metadata.Chapter,
) (metadata.ComicInfoXML, error) {
	withComicInfoXML, ok := mangaChapter.(mangadata.ChapterWithComicInfoXML)
	if ok {
		comicInfo, found, err := withComicInfoXML.ComicInfoXML()
		if err != nil {
			return metadata.ComicInfoXML{}, err
		}
		if found {
			return comicInfo, nil
		}
	}
	return metadata.ToComicInfoXML(mangaChapter.Volume().Manga().Metadata(), metaChapter), nil
}

// MangaCover gets the cover a download writes as cover.jpg.
func (c *Client) MangaCover(manga mangadata.Manga) ([]byte, error) {
	return c.MangaCoverContext(context.Background(), manga)
}

// MangaCoverContext gets the cover a download writes as cover.jpg: the provider's
// (manga.Info().Cover), else its metadata's.
func (c *Client) MangaCoverContext(ctx context.Context, manga mangadata.Manga) ([]byte, error) {
	var buf bytes.Buffer
	err := c.downloadMangaImage(ctx, manga, mangaImageCover, &buf)
	return buf.Bytes(), err
}

// MangaCoverImage gets the image of one of the manga's covers (MangaCovers).
func (c *Client) MangaCoverImage(manga mangadata.Manga, cover MangaCover) ([]byte, error) {
	return c.MangaCoverImageContext(context.Background(), manga, cover)
}

// MangaCoverImageContext is MangaCoverImage with a context.
func (c *Client) MangaCoverImageContext(ctx context.Context, manga mangadata.Manga, cover MangaCover) ([]byte, error) {
	var buf bytes.Buffer
	err := c.downloadImage(ctx, cover.URL, origin(manga.Info().URL), mangaImageCover, &buf)
	return buf.Bytes(), err
}

// downloadMangaImage will download image related to manga.
//
// For example this can be either banner image or cover image.
//
// The manga page's origin is sent as the Referer for images that come from the provider,
// like a browser does for cross-origin images (some image hosts refuse the full page url).
func (c *Client) downloadMangaImage(
	ctx context.Context,
	manga mangadata.Manga,
	mangaImage mangaImage,
	out io.Writer,
) error {
	c.logger.Log("downloading %s image", mangaImage)
	URL, fromProvider, err := mangaImageURL(manga, mangaImage)
	if err != nil {
		return err
	}
	var referer string
	if fromProvider {
		referer = origin(manga.Info().URL)
	}
	return c.downloadImage(ctx, URL, referer, mangaImage, out)
}

// downloadImage downloads the image at URL, sending the Referer unless it's empty.
func (c *Client) downloadImage(ctx context.Context, URL, referer string, mangaImage mangaImage, out io.Writer) error {
	if URL == "" {
		return fmt.Errorf("no %s image url", mangaImage)
	}
	c.logger.Log("%s image url: %s", mangaImage, URL)

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, URL, nil)
	if err != nil {
		return fmt.Errorf("download %s: %w", mangaImage, err)
	}

	if referer != "" {
		request.Header.Set("Referer", referer)
	}
	request.Header.Set("User-Agent", c.options.UserAgent)
	request.Header.Set("Accept", imageAccept)

	response, err := c.options.HTTPClient.Do(request)
	if err != nil {
		return fmt.Errorf("download %s: %w", mangaImage, err)
	}

	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: GET %s: %d %s", mangaImage, URL, response.StatusCode, strings.ToLower(http.StatusText(response.StatusCode)))
	}

	data, err := io.ReadAll(io.LimitReader(response.Body, maxMangaImageSize+1))
	if err != nil {
		return fmt.Errorf("download %s: %w", mangaImage, err)
	}
	if len(data) > maxMangaImageSize {
		return fmt.Errorf("download %s: GET %s: bigger than %d MB", mangaImage, URL, maxMangaImageSize>>20)
	}
	// some image hosts answer application/octet-stream, so the content decides then
	contentType := response.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "image/") {
		contentType = http.DetectContentType(data)
	}
	if !strings.HasPrefix(contentType, "image/") {
		return fmt.Errorf("download %s: GET %s: not an image (%s)", mangaImage, URL, contentType)
	}
	if _, err := out.Write(data); err != nil {
		return fmt.Errorf("download %s: %w", mangaImage, err)
	}
	return nil
}

// origin of rawURL ("https://host/"), empty if it isn't an absolute url.
func origin(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/"
}

// mangaImageURL returns the image's URL, and whether it's the provider's
// instead of the metadata's.
func mangaImageURL(manga mangadata.Manga, image mangaImage) (string, bool, error) {
	var fromProvider string
	var fromMetadata func(metadata.Metadata) string
	switch image {
	case mangaImageCover:
		fromProvider, fromMetadata = manga.Info().Cover, metadata.Metadata.Cover
	case mangaImageBanner:
		fromProvider, fromMetadata = manga.Info().Banner, metadata.Metadata.Banner
	default:
		return "", false, fmt.Errorf("unknown manga image type %q", image)
	}
	if fromProvider != "" {
		return fromProvider, true, nil
	}
	if meta := manga.Metadata(); meta != nil {
		return fromMetadata(meta), false, nil
	}
	return "", false, nil
}

// getSeriesJSON gets SeriesJSON from the chapter.
//
// It tries to check if chapter manga implements MangaWithSeriesJSON
// in case of failure it will use the provided metadata.
//
// The metadata that it uses as fallback could be set by the provider,
// by the client or by libmangal (when no metadata is found it searches for it).
func (c *Client) getSeriesJSON(
	manga mangadata.Manga,
) (metadata.SeriesJSON, error) {
	withSeriesJSON, ok := manga.(mangadata.MangaWithSeriesJSON)
	if ok {
		seriesJSON, found, err := withSeriesJSON.SeriesJSON()
		if err != nil {
			return metadata.SeriesJSON{}, err
		}
		if found {
			return seriesJSON, nil
		}
	}

	return metadata.ToSeriesJSON(manga.Metadata()), nil
}

// writeSeriesJSON writes the series.json file to disk.
func (c *Client) writeSeriesJSON(
	manga mangadata.Manga,
	out io.Writer,
) error {
	c.logger.Log("writing %s", metadata.FilenameSeriesJSON)

	seriesJSON, err := c.getSeriesJSON(manga)
	if err != nil {
		return err
	}

	marshalled, err := seriesJSON.Marshal()
	if err != nil {
		return err
	}

	_, err = out.Write(marshalled)
	return err
}
