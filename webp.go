package libmangal

import (
	"bytes"
	"context"
	"image"
	"image/gif"
	"image/png"
	"net/http"
	"runtime"

	"github.com/gen2brain/avif"
	"github.com/gen2brain/vpx/webp"
	"github.com/luevano/libmangal/mangadata"
	"golang.org/x/sync/errgroup"
)

// DefaultImageQuality is the quality used when DownloadOptions.ImageQuality is 0.
const DefaultImageQuality = 90

// convertToWebP encodes the pages as lossy WebP, GOMAXPROCS at a time. A page keeps its
// original bytes when it already is WebP (decoders return limited-range YCbCr, encoding that
// again washes out the blacks), when it can't be decoded or encoded (logged: WebP stops at
// 16383 px a side), or when the WebP wouldn't be smaller (usual for JPEGs).
func (c *Client) convertToWebP(ctx context.Context, pages []mangadata.PageWithImage, quality int) error {
	if quality == 0 {
		quality = DefaultImageQuality
	}
	c.logger.Log("converting %d pages to WebP (quality %d)", len(pages), quality)

	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(runtime.GOMAXPROCS(0))
	for i, page := range pages {
		g.Go(func() error {
			if err := ctx.Err(); err != nil {
				return err
			}
			data := page.Image()
			if http.DetectContentType(data) == "image/webp" {
				return nil
			}
			img, format, err := image.Decode(bytes.NewReader(data))
			if err != nil {
				c.logger.Log("page #%03d: not converted to WebP: %s", i+1, err)
				return nil
			}
			var buf bytes.Buffer
			if err := webp.Encode(&buf, img, webp.EncodeOptions{Quality: quality, Method: 4, Threads: 1}); err != nil {
				c.logger.Log("page #%03d: not converted to WebP: encode %s: %s", i+1, format, err)
				return nil
			}
			if buf.Len() >= len(data) {
				c.logger.Log("page #%03d: kept as %s: WebP isn't smaller (%d >= %d bytes)", i+1, format, buf.Len(), len(data))
				return nil
			}
			page.SetImage(buf.Bytes())
			return nil
		})
	}
	return g.Wait()
}

// pdfImage is the page image to give pdfcpu, which takes JPEG, PNG, TIFF and WebP. It reads
// WebP's limited-range YCbCr as full range, washing out the blacks, so a WebP page goes as a
// PNG decoded right; GIF (its first frame) and AVIF pages go as PNGs too. A page that fails
// stays as it is.
func pdfImage(data []byte) []byte {
	var img image.Image
	var err error
	switch {
	case http.DetectContentType(data) == "image/webp":
		img, err = webp.Decode(bytes.NewReader(data), webp.Options{ToRGBA: true})
	case http.DetectContentType(data) == "image/gif":
		img, err = gif.Decode(bytes.NewReader(data))
	case isAVIF(data):
		img, err = avif.Decode(bytes.NewReader(data))
	default:
		return data
	}
	if err != nil {
		return data
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return data
	}
	return buf.Bytes()
}

// isAVIF: the data starts with an AVIF file type box (still or animated).
func isAVIF(data []byte) bool {
	return len(data) >= 12 && string(data[4:8]) == "ftyp" && (string(data[8:12]) == "avif" || string(data[8:12]) == "avis")
}
