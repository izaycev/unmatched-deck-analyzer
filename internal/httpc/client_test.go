package httpc

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeSleeper записывает запрошенные паузы вместо реального ожидания.
type fakeSleeper struct {
	mu     sync.Mutex
	sleeps []time.Duration
}

func (f *fakeSleeper) sleep(_ context.Context, d time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sleeps = append(f.sleeps, d)
	return nil
}

func newTestClient(t *testing.T, retries int) (*Client, *fakeSleeper) {
	t.Helper()
	fs := &fakeSleeper{}
	c := New(Options{UserAgent: "umatch-test/1", RatePerSec: 1000, MaxRetries: retries, BaseBackoff: 100 * time.Millisecond})
	c.sleep = fs.sleep
	c.limiter.sleep = func(context.Context, time.Duration) error { return nil }
	return c, fs
}

func TestUserAgentAndSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "umatch-test/1" {
			t.Errorf("User-Agent = %q", r.Header.Get("User-Agent"))
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	c, _ := newTestClient(t, 3)
	resp, err := c.Get(context.Background(), srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Body) != `{"ok":true}` || resp.Attempts != 1 {
		t.Errorf("неожиданный ответ: %+v", resp)
	}
}

func TestRetryOn5xx(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if n.Add(1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	c, fs := newTestClient(t, 5)
	resp, err := c.Get(context.Background(), srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Attempts != 3 {
		t.Errorf("ожидали 3 попытки, было %d", resp.Attempts)
	}
	if len(fs.sleeps) != 2 {
		t.Fatalf("ожидали 2 паузы, было %v", fs.sleeps)
	}
	// Экспоненциальный рост: вторая пауза примерно вдвое больше первой (с учётом разброса ±20%).
	if fs.sleeps[1] < fs.sleeps[0] {
		t.Errorf("паузы должны расти: %v", fs.sleeps)
	}
}

func TestRespect429RetryAfter(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if n.Add(1) == 1 {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	c, fs := newTestClient(t, 3)
	before := c.Limiter().Interval()
	if _, err := c.Get(context.Background(), srv.URL, nil); err != nil {
		t.Fatal(err)
	}
	if len(fs.sleeps) != 1 || fs.sleeps[0] < 7*time.Second {
		t.Errorf("должны подождать не меньше Retry-After=7s: %v", fs.sleeps)
	}
	if c.Limiter().Interval() <= before {
		t.Errorf("после 429 интервал должен увеличиться: было %v, стало %v", before, c.Limiter().Interval())
	}
}

func TestRetryAfterTooLong(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "86400")
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	c, fs := newTestClient(t, 3)
	_, err := c.Get(context.Background(), srv.URL, nil)
	if err == nil {
		t.Fatal("ожидали ошибку: сайт просит ждать сутки")
	}
	if len(fs.sleeps) != 0 {
		t.Errorf("не должны были ждать: %v", fs.sleeps)
	}
}

func TestNoRetryOn404(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		http.NotFound(w, nil)
	}))
	defer srv.Close()
	c, _ := newTestClient(t, 5)
	_, err := c.Get(context.Background(), srv.URL, nil)
	var se *StatusError
	if !errors.As(err, &se) || se.Status != 404 {
		t.Fatalf("ожидали StatusError 404, получили %v", err)
	}
	if n.Load() != 1 {
		t.Errorf("404 нельзя повторять, было %d запросов", n.Load())
	}
}

func TestGiveUpAfterMaxRetries(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	c, _ := newTestClient(t, 2)
	if _, err := c.Get(context.Background(), srv.URL, nil); err == nil {
		t.Fatal("ожидали ошибку")
	}
	if n.Load() != 3 {
		t.Errorf("ожидали 1 попытку + 2 повтора, было %d", n.Load())
	}
}

func TestBlockedStops(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`<html><title>Just a moment...</title><script src="/cdn-cgi/challenge-platform/x.js"></script></html>`))
	}))
	defer srv.Close()
	c, _ := newTestClient(t, 5)
	_, err := c.Get(context.Background(), srv.URL, nil)
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("ожидали ErrBlocked, получили %v", err)
	}
	if n.Load() != 1 {
		t.Errorf("при защите от ботов нельзя повторять, было %d запросов", n.Load())
	}
}

func TestIsBlockedIgnoresNormalPages(t *testing.T) {
	if IsBlocked(200, http.Header{}, []byte("please solve the captcha")) {
		t.Error("страница 200 без заголовка cf-mitigated не считается блокировкой")
	}
	h := http.Header{}
	h.Set("cf-mitigated", "challenge")
	if !IsBlocked(200, h, nil) {
		t.Error("cf-mitigated: challenge — это блокировка")
	}
}

func TestParseRetryAfterDate(t *testing.T) {
	now := time.Date(2026, 9, 28, 12, 0, 0, 0, time.UTC)
	d, ok := parseRetryAfter(now.Add(30*time.Second).Format(http.TimeFormat), now)
	if !ok || d != 30*time.Second {
		t.Errorf("parseRetryAfter(date) = %v, %v", d, ok)
	}
	if _, ok := parseRetryAfter("soon", now); ok {
		t.Error("мусор не должен разбираться")
	}
}

func TestLimiterSpacing(t *testing.T) {
	cur := time.Unix(0, 0)
	var waits []time.Duration
	l := NewLimiter(time.Second, func() time.Time { return cur }, func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		cur = cur.Add(d)
		return nil
	})
	for range 3 {
		if err := l.Wait(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	want := []time.Duration{0, time.Second, time.Second}
	for i := range want {
		if waits[i] != want[i] {
			t.Fatalf("паузы %v, ожидали %v", waits, want)
		}
	}
}

func TestConditionalHeadersPassed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `"abc"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"abc"`)
		_, _ = w.Write([]byte("{}"))
	}))
	defer srv.Close()
	c, _ := newTestClient(t, 0)
	resp, err := c.Get(context.Background(), srv.URL, http.Header{"If-None-Match": {`"abc"`}})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != http.StatusNotModified {
		t.Errorf("ожидали 304, получили %d", resp.Status)
	}
}
