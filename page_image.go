package libmangal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/luevano/libmangal/netutil"
	"github.com/luevano/libmangal/progress"
)

// imageAccept is the Accept header of image requests, what a browser sends.
const imageAccept = "image/webp,image/apng,image/*,*/*;q=0.8"

// PageImageRequest is what FetchPageImage gets: a page image URL with the headers and
// cookies the site wants. Without an Accept header, FetchPageImage sends imageAccept.
type PageImageRequest struct {
	URL     string
	Headers map[string]string
	Cookies map[string]string
}

// Defaults of FetchPageImageOptions.
const (
	// DefaultPageRetries: How many times a page is tried again after a 429.
	DefaultPageRetries = 3
	// DefaultPageRetryWait: The first wait without Retry-After, doubled each time.
	DefaultPageRetryWait = 5 * time.Second
	// DefaultMaxPageRetryWait caps each wait, Retry-After included.
	DefaultMaxPageRetryWait = time.Minute
	// DefaultMaxPageImageSize: Larger images are an error.
	DefaultMaxPageImageSize int64 = 100 << 20
)

// FetchPageImageOptions of FetchPageImage, the zero value takes the defaults.
type FetchPageImageOptions struct {
	// Retries after a 429, DefaultPageRetries if 0, none if negative.
	Retries int

	// FailureRetries after a 5xx (but 501), a network error or a body that isn't an image
	// (ErrNotImage), Retries if 0, none if negative: a provider with other servers to try,
	// or a client retrying 5xx itself, passes -1.
	FailureRetries int

	// RetryWait is the first wait without Retry-After, doubled each time (each wait
	// jittered by up to half of it either way), DefaultPageRetryWait if 0.
	RetryWait time.Duration

	// MaxRetryWait caps each wait, DefaultMaxPageRetryWait if 0.
	MaxRetryWait time.Duration

	// MaxSize of the image, DefaultMaxPageImageSize if 0.
	MaxSize int64

	// OnRetry is called before each wait after a 429 (retry counts from 1). Other retries
	// are reported with progress.Report.
	OnRetry func(retry int, wait time.Duration)

	// StatusError makes the error of a response other than 200 and 429 (its body is closed
	// after), a 5xx's is still retried. Nil gives "GET <url>: 404 not found".
	StatusError func(request *http.Request, response *http.Response) error
}

func (o FetchPageImageOptions) withDefaults() FetchPageImageOptions {
	if o.Retries == 0 {
		o.Retries = DefaultPageRetries
	}
	o.Retries = max(o.Retries, 0)
	if o.FailureRetries == 0 {
		o.FailureRetries = o.Retries
	}
	o.FailureRetries = max(o.FailureRetries, 0)
	if o.RetryWait <= 0 {
		o.RetryWait = DefaultPageRetryWait
	}
	if o.MaxRetryWait <= 0 {
		o.MaxRetryWait = DefaultMaxPageRetryWait
	}
	if o.MaxSize <= 0 {
		o.MaxSize = DefaultMaxPageImageSize
	}
	return o
}

// FetchPageImage gets a page image with a GET, sending the request's headers and cookies.
// A 429 is tried again (FetchPageImageOptions.Retries), so is a 5xx (but 501), a network
// error or a body that isn't an image (ErrNotImage, FailureRetries), waiting Retry-After or a
// doubling wait with jitter; a last 429 is a *netutil.RateLimitError (matches ErrRateLimited) saying how long
// to wait. Other statuses than 200 are errors, so is an image over MaxSize.
func FetchPageImage(ctx context.Context, client *http.Client, page PageImageRequest, options FetchPageImageOptions) ([]byte, error) {
	options = options.withDefaults()
	wait := options.RetryWait
	limited, failed := 0, 0
	for {
		image, again, after, err := fetchPageImage(ctx, client, page, options)
		if !again {
			return image, err
		}
		retry, retries := &failed, options.FailureRetries
		if errors.Is(err, ErrRateLimited) {
			retry, retries = &limited, options.Retries
		}
		if *retry == retries {
			// the caller may wait longer, as long as the next try here would have
			var rateLimit *netutil.RateLimitError
			if errors.As(err, &rateLimit) && rateLimit.RetryAfter == 0 {
				rateLimit.RetryAfter = min(wait, options.MaxRetryWait)
			}
			return image, err
		}
		if after == 0 {
			// jitter, so pages failing together don't all come back at once
			after = wait/2 + rand.N(wait)
			wait *= 2
		}
		after = min(after, options.MaxRetryWait)
		*retry++
		if retry == &limited {
			if options.OnRetry != nil {
				options.OnRetry(limited, after)
			}
		} else {
			progress.Report(ctx, progress.Status{Message: fmt.Sprintf("%s, retry %d/%d in %s", err, failed, retries, after.Round(100*time.Millisecond))})
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(after):
		}
	}
}

// fetchPageImage gets the page once; again is whether it's worth trying again, after how
// long the site asked to wait (a 429's Retry-After, 0 when it didn't say).
func fetchPageImage(ctx context.Context, client *http.Client, page PageImageRequest, options FetchPageImageOptions) (image []byte, again bool, after time.Duration, err error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, page.URL, nil)
	if err != nil {
		return nil, false, 0, err
	}
	for key, value := range page.Headers {
		request.Header.Set(key, value)
	}
	if request.Header.Get("Accept") == "" {
		request.Header.Set("Accept", imageAccept)
	}
	for key, value := range page.Cookies {
		request.AddCookie(&http.Cookie{Name: key, Value: value})
	}

	response, err := client.Do(request)
	if err != nil {
		return nil, ctx.Err() == nil && transient(err), 0, err
	}
	defer response.Body.Close()

	switch status := response.StatusCode; {
	case status == http.StatusOK:
	case status == http.StatusTooManyRequests:
		after := netutil.RetryAfter(response.Header.Get("Retry-After"))
		return nil, true, after, fmt.Errorf("GET %s: %w", page.URL, &netutil.RateLimitError{RetryAfter: after})
	default:
		again := status >= 500 && status != http.StatusNotImplemented
		if options.StatusError != nil {
			return nil, again, 0, options.StatusError(request, response)
		}
		return nil, again, 0, fmt.Errorf("GET %s: %d %s", page.URL, status, strings.ToLower(http.StatusText(status)))
	}

	image, err = io.ReadAll(io.LimitReader(response.Body, options.MaxSize+1))
	if err != nil {
		return nil, ctx.Err() == nil, 0, fmt.Errorf("GET %s: %w", page.URL, err)
	}
	if int64(len(image)) > options.MaxSize {
		return nil, false, 0, fmt.Errorf("response over %d bytes", options.MaxSize)
	}
	if err := checkImage(image); err != nil {
		return nil, true, 0, fmt.Errorf("GET %s: %w", page.URL, err)
	}
	return image, false, 0, nil
}

// transient: a request error worth trying again, the connection timed out, was refused or
// cut, not a refused address or a bad url.
func transient(err error) bool {
	var netErr net.Error
	var dnsErr *net.DNSError
	switch {
	case errors.As(err, &dnsErr):
		return dnsErr.IsTimeout || dnsErr.IsTemporary
	case errors.As(err, &netErr) && netErr.Timeout():
		return true
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	return slices.ContainsFunc(connErrors, func(target error) bool { return errors.Is(err, target) })
}

// connErrors: a refused, reset or aborted connection, a broken pipe (more on windows).
var connErrors = []error{syscall.ECONNRESET, syscall.ECONNREFUSED, syscall.ECONNABORTED, syscall.EPIPE}

// checkImage fails (ErrNotImage) for what's surely no image: nothing, or an HTML page (a
// site's error or challenge page answered with a 200). Any other content passes, the
// formats http doesn't sniff (AVIF, JXL) and encrypted ones (MangaPlus) included.
func checkImage(data []byte) error {
	if len(data) == 0 {
		return fmt.Errorf("%w: empty body", ErrNotImage)
	}
	if strings.HasPrefix(http.DetectContentType(data), "text/html") {
		return fmt.Errorf("%w: got an html page", ErrNotImage)
	}
	return nil
}
