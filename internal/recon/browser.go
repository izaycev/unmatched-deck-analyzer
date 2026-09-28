package recon

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// BrowserOptions — параметры записи сетевых запросов через headless Chrome.
type BrowserOptions struct {
	BaseURL     string
	Paths       []string      // пути страниц, например "/", "/decks"
	ChromePath  string        // пусто — искать автоматически
	Headful     bool          // показывать окно браузера
	PageTimeout time.Duration // сколько ждать одну страницу
	IdleTime    time.Duration // сколько сеть должна «молчать», чтобы считать страницу загруженной
	Pause       time.Duration // пауза между страницами (вежливость)
	Scroll      bool          // прокрутить страницу вниз, чтобы поймать подгрузку (пагинацию)
	UATag       string        // добавка к User-Agent браузера, например "umatch-recon/0.1.0"
	Logger      *slog.Logger
}

// FindChrome ищет исполняемый файл Chrome/Chromium.
func FindChrome(explicit string) string {
	if explicit != "" {
		return explicit
	}
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	for _, p := range []string{"/opt/pw-browsers/chromium", "/usr/bin/chromium", "/snap/bin/chromium"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// CapturePages открывает страницы по очереди и записывает все сетевые запросы.
// Тела JSON/XHR/fetch-ответов сохраняются в RequestRecord.Body.
func CapturePages(ctx context.Context, o BrowserOptions) ([]*PageCapture, error) {
	if o.PageTimeout <= 0 {
		o.PageTimeout = 60 * time.Second
	}
	if o.IdleTime <= 0 {
		o.IdleTime = 2 * time.Second
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	allocOpts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	allocOpts = append(allocOpts, chromedp.WindowSize(1366, 900))
	if o.Headful {
		allocOpts = append(allocOpts, chromedp.Flag("headless", false))
	}
	chromePath := FindChrome(o.ChromePath)
	if chromePath == "" {
		return nil, ErrNoChrome
	}
	allocOpts = append(allocOpts, chromedp.ExecPath(chromePath))
	if os.Geteuid() == 0 {
		// Под root Chrome без этого флага не стартует (например, в контейнере).
		allocOpts = append(allocOpts, chromedp.NoSandbox)
	}
	allocCtx, cancelAlloc := chromedp.NewExecAllocator(ctx, allocOpts...)
	defer cancelAlloc()
	bctx, cancelBrowser := chromedp.NewContext(allocCtx)
	defer cancelBrowser()

	var ua string
	if err := chromedp.Run(bctx, chromedp.ActionFunc(func(ctx context.Context) error {
		var err error
		_, _, _, ua, _, err = browser.GetVersion().Do(ctx)
		return err
	})); err != nil {
		return nil, fmt.Errorf("не удалось запустить Chrome/Chromium (укажите путь в UMATCH_CHROME_PATH): %w", err)
	}
	if o.UATag != "" {
		ua = ua + " " + o.UATag
	}

	var pages []*PageCapture
	seq := 0
	for i, p := range o.Paths {
		if i > 0 && o.Pause > 0 {
			if err := sleepCtx(ctx, o.Pause); err != nil {
				return pages, err
			}
		}
		pc := capturePage(bctx, o, p, ua, &seq)
		pages = append(pages, pc)
		o.Logger.Info("страница записана", "path", p, "title", pc.Title, "requests", len(pc.Requests), "status", pc.DocStatus)
		if pc.Blocked {
			o.Logger.Error("обнаружена защита от ботов — останавливаем разведку", "path", p, "reason", pc.BlockReason)
			break
		}
	}
	return pages, nil
}

type tracker struct {
	mu       sync.Mutex
	byID     map[network.RequestID]*RequestRecord
	order    []*RequestRecord
	inflight map[network.RequestID]bool
	lastAct  time.Time
	scrolled bool
	bodies   sync.WaitGroup
}

func (t *tracker) touch() { t.lastAct = time.Now() }

func capturePage(bctx context.Context, o BrowserOptions, path, ua string, seq *int) *PageCapture {
	full := strings.TrimRight(o.BaseURL, "/") + path
	pc := &PageCapture{Path: path, URL: full}

	tctx, cancelTab := chromedp.NewContext(bctx)
	defer cancelTab()
	tctx, cancelTimeout := context.WithTimeout(tctx, o.PageTimeout+30*time.Second)
	defer cancelTimeout()

	tr := &tracker{byID: map[network.RequestID]*RequestRecord{}, inflight: map[network.RequestID]bool{}}
	tr.touch()

	chromedp.ListenTarget(tctx, func(ev any) {
		tr.mu.Lock()
		defer tr.mu.Unlock()
		switch e := ev.(type) {
		case *network.EventRequestWillBeSent:
			tr.touch()
			if prev, ok := tr.byID[e.RequestID]; ok && e.RedirectResponse != nil {
				// Редирект: закрываем прошлую запись и начинаем новую под тем же ID.
				prev.Status = int(e.RedirectResponse.Status)
				prev.ResponseHeaders = pickHeaders(e.RedirectResponse.Headers)
			}
			*seq++
			rec := &RequestRecord{
				Seq:            *seq,
				Page:           path,
				Method:         e.Request.Method,
				URL:            e.Request.URL,
				ResourceType:   string(e.Type),
				RequestHeaders: pickHeaders(e.Request.Headers),
				PostData:       postData(e.Request),
				AfterScroll:    tr.scrolled,
			}
			tr.byID[e.RequestID] = rec
			tr.order = append(tr.order, rec)
			tr.inflight[e.RequestID] = true
		case *network.EventResponseReceived:
			tr.touch()
			if rec, ok := tr.byID[e.RequestID]; ok && e.Response != nil {
				rec.Status = int(e.Response.Status)
				rec.MimeType = e.Response.MimeType
				rec.ResponseHeaders = pickHeaders(e.Response.Headers)
				rec.FromCache = e.Response.FromDiskCache || e.Response.FromServiceWorker
				if rec.ResourceType == "" {
					rec.ResourceType = string(e.Type)
				}
			}
		case *network.EventLoadingFinished:
			tr.touch()
			delete(tr.inflight, e.RequestID)
			rec, ok := tr.byID[e.RequestID]
			if !ok {
				return
			}
			rec.EncodedBytes = int64(e.EncodedDataLength)
			if wantBody(rec) {
				id := e.RequestID
				tr.bodies.Add(1)
				go func() {
					defer tr.bodies.Done()
					var body []byte
					err := chromedp.Run(tctx, chromedp.ActionFunc(func(ctx context.Context) error {
						var err error
						body, err = network.GetResponseBody(id).Do(ctx)
						return err
					}))
					tr.mu.Lock()
					defer tr.mu.Unlock()
					if err != nil {
						rec.Error = "тело ответа недоступно: " + err.Error()
						return
					}
					rec.Body = body
				}()
			}
		case *network.EventLoadingFailed:
			tr.touch()
			delete(tr.inflight, e.RequestID)
			if rec, ok := tr.byID[e.RequestID]; ok {
				rec.Error = e.ErrorText
			}
		}
	})

	err := chromedp.Run(tctx,
		network.Enable(),
		emulation.SetUserAgentOverride(ua),
		chromedp.Navigate(full),
	)
	if err != nil {
		pc.Error = err.Error()
	}
	waitIdle(tctx, tr, o.IdleTime, o.PageTimeout)

	if o.Scroll && pc.Error == "" {
		tr.mu.Lock()
		tr.scrolled = true
		tr.mu.Unlock()
		_ = chromedp.Run(tctx, chromedp.Evaluate(`window.scrollTo(0, document.body.scrollHeight)`, nil))
		waitIdle(tctx, tr, o.IdleTime, o.PageTimeout/2)
	}

	var links []Link
	var textLen int
	_ = chromedp.Run(tctx,
		chromedp.Title(&pc.Title),
		chromedp.Location(&pc.FinalURL),
		chromedp.Evaluate(`Array.from(document.querySelectorAll('a[href]')).map(a => ({text: (a.innerText || a.title || '').trim().slice(0, 80), href: a.href}))`, &links),
		chromedp.Evaluate(`document.body ? document.body.innerText.length : 0`, &textLen),
	)
	pc.Links = dedupLinks(links)
	pc.TextLength = textLen

	// Ждём фоновые чтения тел ответов, но не бесконечно.
	done := make(chan struct{})
	go func() { tr.bodies.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		o.Logger.Warn("не все тела ответов успели прочитаться", "path", path)
	}

	tr.mu.Lock()
	pc.Requests = append(pc.Requests, tr.order...)
	tr.mu.Unlock()
	for _, r := range pc.Requests {
		if r.ResourceType == string(network.ResourceTypeDocument) && sameURL(r.URL, full) {
			pc.DocStatus = r.Status
			break
		}
	}
	pc.Blocked, pc.BlockReason = detectBlockedPage(pc)
	return pc
}

// waitIdle ждёт, пока не останется незавершённых запросов в течение idle, но не дольше limit.
func waitIdle(ctx context.Context, tr *tracker, idle, limit time.Duration) {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		tr.mu.Lock()
		quiet := len(tr.inflight) == 0 && time.Since(tr.lastAct) >= idle
		tr.mu.Unlock()
		if quiet {
			return
		}
		if sleepCtx(ctx, 200*time.Millisecond) != nil {
			return
		}
	}
}

func wantBody(r *RequestRecord) bool {
	if r.Status < 200 || r.Status >= 300 {
		return false
	}
	switch r.ResourceType {
	case string(network.ResourceTypeXHR), string(network.ResourceTypeFetch):
		return true
	}
	m := strings.ToLower(r.MimeType)
	return strings.Contains(m, "json") || strings.Contains(m, "graphql")
}

// интересные заголовки; значения cookie и авторизации скрываем
var keepHeaders = map[string]bool{
	"accept": true, "content-type": true, "content-length": true, "cache-control": true,
	"etag": true, "last-modified": true, "age": true, "expires": true, "vary": true,
	"x-total-count": true, "link": true, "server": true, "via": true,
	"retry-after": true, "x-ratelimit-limit": true, "x-ratelimit-remaining": true, "x-ratelimit-reset": true,
	"ratelimit": true, "ratelimit-policy": true, "cf-cache-status": true, "cf-mitigated": true,
	"access-control-allow-origin": true, "x-powered-by": true, "user-agent": true, "referer": true,
	"x-requested-with": true,
}

var secretHeaders = map[string]bool{"cookie": true, "set-cookie": true, "authorization": true, "x-api-key": true}

func pickHeaders(h network.Headers) map[string]string {
	out := map[string]string{}
	for k, v := range h {
		lk := strings.ToLower(k)
		switch {
		case secretHeaders[lk]:
			out[lk] = "<скрыто>"
		case keepHeaders[lk]:
			out[lk] = fmt.Sprint(v)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func postData(r *network.Request) string {
	if r == nil || !r.HasPostData {
		return ""
	}
	var sb strings.Builder
	for _, e := range r.PostDataEntries {
		if b, err := base64.StdEncoding.DecodeString(e.Bytes); err == nil {
			sb.Write(b)
		}
	}
	s := sb.String()
	if len(s) > 2000 {
		s = s[:2000] + "…"
	}
	return s
}

func dedupLinks(in []Link) []Link {
	seen := map[string]bool{}
	var out []Link
	for _, l := range in {
		if l.Href == "" || seen[l.Href] {
			continue
		}
		seen[l.Href] = true
		out = append(out, l)
	}
	return out
}

func sameURL(a, b string) bool {
	ua, err1 := url.Parse(a)
	ub, err2 := url.Parse(b)
	if err1 != nil || err2 != nil {
		return a == b
	}
	return ua.Host == ub.Host && strings.TrimRight(ua.Path, "/") == strings.TrimRight(ub.Path, "/")
}

var blockTitles = []string{"just a moment", "attention required", "access denied", "are you a robot", "ddos-guard", "verify you are human"}

func detectBlockedPage(pc *PageCapture) (bool, string) {
	t := strings.ToLower(pc.Title)
	for _, m := range blockTitles {
		if strings.Contains(t, m) {
			return true, fmt.Sprintf("заголовок страницы %q похож на проверку от ботов", pc.Title)
		}
	}
	for _, r := range pc.Requests {
		if strings.Contains(r.URL, "challenges.cloudflare.com") || strings.Contains(r.URL, "/cdn-cgi/challenge-platform/") {
			return true, "страница загружает скрипт проверки Cloudflare: " + r.URL
		}
		if strings.EqualFold(r.ResponseHeaders["cf-mitigated"], "challenge") {
			return true, "ответ с заголовком cf-mitigated: challenge: " + r.URL
		}
	}
	switch pc.DocStatus {
	case 403, 429:
		return true, fmt.Sprintf("основной документ вернул HTTP %d", pc.DocStatus)
	}
	return false, ""
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// ErrNoChrome — Chrome/Chromium не найден.
var ErrNoChrome = errors.New("Chrome/Chromium не найден: установите браузер или укажите путь в UMATCH_CHROME_PATH")
