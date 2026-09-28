// Package httpc — «вежливый» HTTP-клиент: ограничение скорости, понятный User-Agent,
// повторы с экспоненциальной паузой, уважение к 429 и Retry-After,
// остановка при признаках защиты от ботов (обходить её мы не пытаемся).
package httpc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrBlocked возвращается, когда сайт отвечает капчей или страницей защиты от ботов.
var ErrBlocked = errors.New("сайт включил защиту от ботов (капча/проверка браузера): сбор остановлен, обходить защиту не будем")

// StatusError — ответ с кодом, который не имеет смысла повторять (например, 404).
type StatusError struct {
	URL    string
	Status int
	Body   string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("GET %s: HTTP %d", e.URL, e.Status)
}

// Options — параметры клиента.
type Options struct {
	UserAgent     string
	RatePerSec    float64       // средняя скорость запросов (включая повторы)
	MaxRetries    int           // сколько раз повторять после первой попытки
	Timeout       time.Duration // таймаут одного запроса
	BaseBackoff   time.Duration // первая пауза перед повтором
	MaxBackoff    time.Duration // верхний предел паузы
	MaxRetryAfter time.Duration // если сайт просит ждать дольше — прекращаем
	MaxBodyBytes  int64         // ограничение размера ответа
	Logger        *slog.Logger
	Transport     http.RoundTripper // для тестов; nil — стандартный
	Limiter       *Limiter          // общий ограничитель скорости; nil — создать свой
}

func (o *Options) setDefaults() {
	if o.RatePerSec <= 0 {
		o.RatePerSec = 1
	}
	if o.Timeout <= 0 {
		o.Timeout = 90 * time.Second
	}
	if o.BaseBackoff <= 0 {
		o.BaseBackoff = 2 * time.Second
	}
	if o.MaxBackoff <= 0 {
		o.MaxBackoff = 2 * time.Minute
	}
	if o.MaxRetryAfter <= 0 {
		o.MaxRetryAfter = 10 * time.Minute
	}
	if o.MaxBodyBytes <= 0 {
		o.MaxBodyBytes = 50 << 20
	}
	if o.Logger == nil {
		o.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
}

// Response — результат запроса.
type Response struct {
	URL      string
	Status   int
	Header   http.Header
	Body     []byte
	Elapsed  time.Duration // время последней попытки
	Attempts int
}

// Client — потокобезопасный вежливый клиент.
type Client struct {
	opts    Options
	hc      *http.Client
	limiter *Limiter
	sleep   func(context.Context, time.Duration) error
	now     func() time.Time
}

// New создаёт клиента.
func New(opts Options) *Client {
	opts.setDefaults()
	hc := &http.Client{Timeout: opts.Timeout}
	if opts.Transport != nil {
		hc.Transport = opts.Transport
	}
	c := &Client{opts: opts, hc: hc, sleep: sleepCtx, now: time.Now}
	c.limiter = opts.Limiter
	if c.limiter == nil {
		c.limiter = NewLimiter(time.Duration(float64(time.Second)/opts.RatePerSec), c.now, sleepCtx)
	}
	return c
}

// WithRetries возвращает копию клиента с другим числом повторов и таймаутом
// (0 — оставить прежний). Ограничитель скорости общий с исходным клиентом.
func (c *Client) WithRetries(retries int, timeout time.Duration) *Client {
	cp := *c
	cp.opts.MaxRetries = retries
	if timeout > 0 {
		hc := *c.hc
		hc.Timeout = timeout
		cp.hc = &hc
	}
	return &cp
}

// IsTimeout сообщает, что ошибка вызвана таймаутом запроса.
func IsTimeout(err error) bool {
	var ne interface{ Timeout() bool }
	return errors.As(err, &ne) && ne.Timeout()
}

// Limiter возвращает ограничитель скорости (например, чтобы узнать текущий интервал).
func (c *Client) Limiter() *Limiter { return c.limiter }

// Get выполняет GET-запрос. Дополнительные заголовки (например, If-None-Match) — в hdr.
// Коды 2xx и 304 считаются успешными.
func (c *Client) Get(ctx context.Context, url string, hdr http.Header) (*Response, error) {
	var lastErr error
	var last *Response
	for attempt := 1; ; attempt++ {
		if err := c.limiter.Wait(ctx); err != nil {
			return last, err
		}
		resp, err := c.once(ctx, url, hdr)
		var wait time.Duration
		switch {
		case err != nil:
			if ctx.Err() != nil {
				return last, ctx.Err()
			}
			lastErr = err
			wait = c.backoff(attempt)
		default:
			resp.Attempts = attempt
			last = resp
			if IsBlocked(resp.Status, resp.Header, resp.Body) {
				return resp, ErrBlocked
			}
			if resp.Status < 400 {
				return resp, nil
			}
			se := &StatusError{URL: url, Status: resp.Status, Body: snippet(resp.Body)}
			if !retryable(resp.Status) {
				return resp, se
			}
			lastErr = se
			wait = c.backoff(attempt)
			if ra, ok := parseRetryAfter(resp.Header.Get("Retry-After"), c.now()); ok {
				if ra > c.opts.MaxRetryAfter {
					return resp, fmt.Errorf("сайт просит подождать %v (больше предела %v): %w", ra, c.opts.MaxRetryAfter, se)
				}
				wait = max(wait, ra)
			}
			if resp.Status == http.StatusTooManyRequests {
				// Сайт просит сбавить темп: вдвое увеличиваем интервал до конца запуска.
				iv := c.limiter.SlowDown(2, time.Minute)
				c.opts.Logger.Warn("HTTP 429: снижаем скорость", "url", url, "new_interval", iv)
			}
		}
		if attempt > c.opts.MaxRetries {
			return last, fmt.Errorf("GET %s: не удалось после %d попыток: %w", url, attempt, lastErr)
		}
		c.opts.Logger.Warn("повтор запроса", "url", url, "attempt", attempt, "wait", wait.Round(time.Millisecond), "err", lastErr)
		if err := c.sleep(ctx, wait); err != nil {
			return last, err
		}
	}
}

func (c *Client) once(ctx context.Context, url string, hdr http.Header) (*Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	for k, vs := range hdr {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	req.Header.Set("User-Agent", c.opts.UserAgent)
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "application/json, text/plain;q=0.9, */*;q=0.5")
	}
	start := c.now()
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, c.opts.MaxBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("чтение ответа %s: %w", url, err)
	}
	if int64(len(body)) > c.opts.MaxBodyBytes {
		return nil, fmt.Errorf("ответ %s больше %d байт", url, c.opts.MaxBodyBytes)
	}
	return &Response{
		URL:     url,
		Status:  resp.StatusCode,
		Header:  resp.Header,
		Body:    body,
		Elapsed: c.now().Sub(start),
	}, nil
}

// backoff — экспоненциальная пауза с разбросом ±20%.
func (c *Client) backoff(attempt int) time.Duration {
	d := c.opts.BaseBackoff << min(attempt-1, 16)
	if d <= 0 || d > c.opts.MaxBackoff {
		d = c.opts.MaxBackoff
	}
	jitter := 0.8 + 0.4*rand.Float64() //nolint:gosec // криптостойкость не нужна
	return time.Duration(float64(d) * jitter)
}

func retryable(status int) bool {
	switch status {
	case http.StatusRequestTimeout, http.StatusTooEarly, http.StatusTooManyRequests,
		http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	}
	return false
}

// parseRetryAfter понимает оба формата заголовка: число секунд и HTTP-дату.
func parseRetryAfter(v string, now time.Time) (time.Duration, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	if n, err := strconv.Atoi(v); err == nil && n >= 0 {
		return time.Duration(n) * time.Second, true
	}
	if t, err := http.ParseTime(v); err == nil {
		d := t.Sub(now)
		if d < 0 {
			d = 0
		}
		return d, true
	}
	return 0, false
}

var blockMarkers = [][]byte{
	[]byte("cf-chl-"),
	[]byte("challenge-platform"),
	[]byte("<title>Just a moment"),
	[]byte("Attention Required! | Cloudflare"),
	[]byte("captcha"),
	[]byte("DDoS-Guard"),
	[]byte("_Incapsula_Resource"),
}

// IsBlocked распознаёт страницы защиты от ботов. Тело проверяется только для
// ответов с ошибкой, чтобы не спутать с обычной страницей, где встречается слово captcha.
func IsBlocked(status int, h http.Header, body []byte) bool {
	if strings.EqualFold(h.Get("Cf-Mitigated"), "challenge") {
		return true
	}
	if status != http.StatusForbidden && status != http.StatusServiceUnavailable && status != http.StatusTooManyRequests {
		return false
	}
	lower := bytes.ToLower(body)
	for _, m := range blockMarkers {
		if bytes.Contains(lower, bytes.ToLower(m)) {
			return true
		}
	}
	return false
}

func snippet(b []byte) string {
	const n = 300
	if len(b) > n {
		return string(b[:n]) + "…"
	}
	return string(b)
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Limiter выдерживает минимальный интервал между запросами.
type Limiter struct {
	mu       sync.Mutex
	interval time.Duration
	next     time.Time
	now      func() time.Time
	sleep    func(context.Context, time.Duration) error
}

// NewLimiter создаёт ограничитель с заданным интервалом.
func NewLimiter(interval time.Duration, now func() time.Time, sleep func(context.Context, time.Duration) error) *Limiter {
	return &Limiter{interval: interval, now: now, sleep: sleep}
}

// Wait ждёт, пока можно будет отправить следующий запрос.
func (l *Limiter) Wait(ctx context.Context) error {
	l.mu.Lock()
	now := l.now()
	wait := l.next.Sub(now)
	if wait < 0 {
		wait = 0
	}
	l.next = now.Add(wait + l.interval)
	l.mu.Unlock()
	return l.sleep(ctx, wait)
}

// SlowDown умножает интервал на factor (не больше maxInterval) и возвращает новый интервал.
func (l *Limiter) SlowDown(factor float64, maxInterval time.Duration) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.interval = min(time.Duration(float64(l.interval)*factor), maxInterval)
	return l.interval
}

// Interval — текущий интервал между запросами.
func (l *Limiter) Interval() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.interval
}
