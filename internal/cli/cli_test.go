package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"umatch/internal/store"
)

// Смоук-тест команды crawl целиком (настройки из окружения, база, логи) на поддельном сайте.
func TestCrawlCommand(t *testing.T) {
	if os.Getenv("UMATCH_TEST_DATABASE_URL") == "" {
		t.Skip("UMATCH_TEST_DATABASE_URL не задан")
	}

	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "api_decks_updated_page1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var page struct {
		Decks []json.RawMessage `json:"decks"`
	}
	if err := json.Unmarshal(b, &page); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/decks" {
			http.NotFound(w, r)
			return
		}
		per, _ := strconv.Atoi(r.URL.Query().Get("perPage"))
		pg, _ := strconv.Atoi(r.URL.Query().Get("currentPage"))
		from := min((pg-1)*per, len(page.Decks))
		to := min(from+per, len(page.Decks))
		_ = json.NewEncoder(w).Encode(map[string]any{"decks": page.Decks[from:to], "total": len(page.Decks)})
	}))
	defer srv.Close()

	dir := t.TempDir()
	t.Setenv("UMATCH_BASE_URL", srv.URL)
	t.Setenv("UMATCH_DATA_DIR", filepath.Join(dir, "data"))
	t.Setenv("UMATCH_LOG_DIR", filepath.Join(dir, "logs"))
	t.Setenv("UMATCH_RATE", "5")
	t.Setenv("UMATCH_PER_PAGE", "8")
	t.Setenv("UMATCH_OUT_DIR", filepath.Join(dir, "out"))

	run := func(args ...string) {
		t.Helper()
		root := NewRootCmd()
		root.SetArgs(append(args, "--env-file", filepath.Join(dir, "none.env")))
		if err := root.ExecuteContext(context.Background()); err != nil {
			t.Fatalf("umatch %v: %v", args, err)
		}
	}
	run("crawl", "--limit", "5")
	run("crawl")
	run("analyze", "--config-dir", filepath.Join("..", "..", "configs"))
	run("report")
	run("export")
	for _, f := range []string{"report.html", "umatch.xlsx", filepath.Join("csv", "decks.csv")} {
		if _, err := os.Stat(filepath.Join(dir, "out", f)); err != nil {
			t.Errorf("нет результата %s: %v", f, err)
		}
	}

	st, err := store.Open(context.Background(), os.Getenv("UMATCH_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	c, err := st.Counts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if c.Fan != len(page.Decks) {
		t.Errorf("в базе %d колод, ожидали %d", c.Fan, len(page.Decks))
	}
	var scored int
	if err := st.DB().QueryRow(context.Background(), "SELECT COUNT(*) FROM deck_scores").Scan(&scored); err != nil || scored != len(page.Decks) {
		t.Errorf("analyze: оценок %d, ожидали %d (%v)", scored, len(page.Decks), err)
	}
	if _, err := os.Stat(filepath.Join(dir, "logs", "umatch.log")); err != nil {
		t.Errorf("нет файла лога: %v", err)
	}
}
