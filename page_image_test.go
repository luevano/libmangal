package libmangal

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/luevano/libmangal/netutil"
	"github.com/luevano/libmangal/progress"
)

func TestFetchPageImageRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, _ := r.Cookie("session")
		if r.Header.Get("Referer") != "https://site.test/" || cookie == nil || cookie.Value != "s" {
			t.Errorf("headers %v", r.Header)
		}
		_, _ = w.Write([]byte("png"))
	}))
	defer server.Close()

	image, err := FetchPageImage(context.Background(), server.Client(), PageImageRequest{
		URL:     server.URL + "/1.png",
		Headers: map[string]string{"Referer": "https://site.test/"},
		Cookies: map[string]string{"session": "s"},
	}, FetchPageImageOptions{})
	if err != nil || string(image) != "png" {
		t.Errorf("got %q, %v", image, err)
	}
}

func TestFetchPageImageStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer server.Close()

	page := PageImageRequest{URL: server.URL + "/1.png"}
	_, err := FetchPageImage(context.Background(), server.Client(), page, FetchPageImageOptions{})
	want := "GET " + server.URL + "/1.png: 404 not found"
	if err == nil || err.Error() != want {
		t.Errorf("wanted %q, got %v", want, err)
	}

	errStatus := errors.New("status")
	_, err = FetchPageImage(context.Background(), server.Client(), page, FetchPageImageOptions{
		StatusError: func(_ *http.Request, response *http.Response) error {
			if response.StatusCode != http.StatusNotFound {
				t.Errorf("status %d", response.StatusCode)
			}
			return errStatus
		},
	})
	if !errors.Is(err, errStatus) {
		t.Errorf("got %v, want StatusError's", err)
	}
}

func TestFetchPageImageMaxSize(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("12345"))
	}))
	defer server.Close()

	page := PageImageRequest{URL: server.URL + "/1.png"}
	if image, err := FetchPageImage(context.Background(), server.Client(), page, FetchPageImageOptions{MaxSize: 5}); err != nil || string(image) != "12345" {
		t.Errorf("at the cap: %q, %v", image, err)
	}
	if _, err := FetchPageImage(context.Background(), server.Client(), page, FetchPageImageOptions{MaxSize: 4}); err == nil {
		t.Error("over the cap: wanted an error")
	}
}

func TestFetchPageImageRetries(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			w.WriteHeader(http.StatusTooManyRequests)
		case 2:
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			_, _ = w.Write([]byte("png"))
		}
	}))
	defer server.Close()

	var waits []time.Duration
	options := FetchPageImageOptions{
		RetryWait: time.Millisecond,
		OnRetry:   func(retry int, wait time.Duration) { waits = append(waits, wait) },
	}
	start := time.Now()
	image, err := FetchPageImage(context.Background(), server.Client(), PageImageRequest{URL: server.URL + "/1.png"}, options)
	if err != nil || string(image) != "png" || calls.Load() != 3 {
		t.Fatalf("got %q, %v after %d calls", image, err, calls.Load())
	}
	if time.Since(start) < time.Second {
		t.Errorf("didn't wait the Retry-After")
	}
	if len(waits) != 2 || waits[0] < time.Millisecond/2 || waits[0] >= 3*time.Millisecond/2 || waits[1] != time.Second {
		t.Errorf("reported waits %v", waits)
	}

	// it gives up after the retries
	calls.Store(0)
	always := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer always.Close()
	page := PageImageRequest{URL: always.URL + "/1.png"}
	options.OnRetry = nil
	_, err = FetchPageImage(context.Background(), always.Client(), page, options)
	if !errors.Is(err, ErrRateLimited) || calls.Load() != DefaultPageRetries+1 {
		t.Errorf("always 429: %v after %d calls", err, calls.Load())
	}
	var rateLimit *netutil.RateLimitError
	if !errors.As(err, &rateLimit) || rateLimit.RetryAfterDuration() <= 0 {
		t.Errorf("the rate limit should say how long to wait: %v", err)
	}

	calls.Store(0)
	if _, err := FetchPageImage(context.Background(), always.Client(), page, FetchPageImageOptions{Retries: -1}); !errors.Is(err, ErrRateLimited) || calls.Load() != 1 {
		t.Errorf("no retries: %v after %d calls", err, calls.Load())
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := FetchPageImage(ctx, always.Client(), page, options); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

func TestFetchPageImageAccept(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Accept")
		_, _ = w.Write([]byte("png"))
	}))
	defer server.Close()
	for _, c := range []struct {
		headers map[string]string
		want    string
	}{
		{nil, imageAccept},
		{map[string]string{"Referer": "x"}, imageAccept},
		{map[string]string{"accept": "image/jpeg"}, "image/jpeg"},
	} {
		if _, err := FetchPageImage(context.Background(), server.Client(), PageImageRequest{URL: server.URL, Headers: c.headers}, FetchPageImageOptions{}); err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("headers %v: Accept %q, want %q", c.headers, got, c.want)
		}
	}
}

func TestFetchPageImageRetriesFailures(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			w.WriteHeader(http.StatusBadGateway)
		case 2:
			_, _ = w.Write([]byte("<!DOCTYPE html><html><body>error</body></html>"))
		case 3:
			// cut in the middle of the body
			w.Header().Set("Content-Length", "100")
			_, _ = w.Write([]byte("png"))
			w.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		default:
			_, _ = w.Write([]byte("png"))
		}
	}))
	defer server.Close()

	var reported []string
	ctx := progress.WithReporter(context.Background(), func(s progress.Status) { reported = append(reported, s.Message) })
	options := FetchPageImageOptions{RetryWait: time.Millisecond, OnRetry: func(int, time.Duration) { t.Error("OnRetry is for 429s") }}
	image, err := FetchPageImage(ctx, server.Client(), PageImageRequest{URL: server.URL + "/1.png"}, options)
	if err != nil || string(image) != "png" || calls.Load() != 4 {
		t.Fatalf("got %q, %v after %d calls", image, err, calls.Load())
	}
	if len(reported) != 3 || !strings.Contains(reported[0], "502 bad gateway, retry 1/3 in ") || !strings.Contains(reported[1], "not an image") || !strings.Contains(reported[2], "unexpected EOF") {
		t.Errorf("reported %q", reported)
	}

	calls.Store(0)
	options.FailureRetries = -1
	if _, err := FetchPageImage(ctx, server.Client(), PageImageRequest{URL: server.URL}, options); err == nil || calls.Load() != 1 {
		t.Errorf("no failure retries: %v after %d calls", err, calls.Load())
	}
	options.FailureRetries = 0

	// not retried: a 404, a 501
	for _, status := range []int{http.StatusNotFound, http.StatusNotImplemented} {
		calls.Store(0)
		failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.WriteHeader(status)
		}))
		if _, err := FetchPageImage(context.Background(), failing.Client(), PageImageRequest{URL: failing.URL}, options); err == nil || calls.Load() != 1 {
			t.Errorf("%d: %v after %d calls", status, err, calls.Load())
		}
		failing.Close()
	}

	// an html page every time: ErrNotImage after the retries
	calls.Store(0)
	html := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte("<html><title>Just a moment...</title></html>"))
	}))
	defer html.Close()
	if _, err := FetchPageImage(context.Background(), html.Client(), PageImageRequest{URL: html.URL}, options); !errors.Is(err, ErrNotImage) || calls.Load() != DefaultPageRetries+1 {
		t.Errorf("html: %v after %d calls", err, calls.Load())
	}

	// a refused connection is retried, a bad url isn't
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	reported = nil
	if _, err := FetchPageImage(ctx, http.DefaultClient, PageImageRequest{URL: closed.URL}, FetchPageImageOptions{Retries: 1, RetryWait: time.Millisecond}); err == nil || len(reported) != 1 {
		t.Errorf("refused: %v, reported %q", err, reported)
	}
	reported = nil
	if _, err := FetchPageImage(ctx, http.DefaultClient, PageImageRequest{URL: "nope://x"}, options); err == nil || len(reported) != 0 {
		t.Errorf("bad url: %v, reported %q", err, reported)
	}
}

func TestCheckImage(t *testing.T) {
	for data, ok := range map[string]bool{
		"":                      false,
		"  <!DOCTYPE html><p>x": false,
		"<html>":                false,
		"\x89PNG\r\n\x1a\n":     true,
		"\xff\xd8\xff\xe0":      true,
		"encrypted\x00\x93":     true,
		"plain text fake":       true,
	} {
		if err := checkImage([]byte(data)); (err == nil) != ok || (err != nil && !errors.Is(err, ErrNotImage)) {
			t.Errorf("%q: %v", data, err)
		}
	}
}
