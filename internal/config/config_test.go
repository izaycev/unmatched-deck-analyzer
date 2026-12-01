package config

import (
	"strings"
	"testing"
	"time"
)

func envMap(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestDefaults(t *testing.T) {
	c, err := FromEnv(envMap(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.RatePerSec != 1 {
		t.Errorf("по умолчанию должен быть 1 запрос/с, получено %v", c.RatePerSec)
	}
	if c.DatabaseURL == "" {
		t.Error("DatabaseURL не должен быть пустым")
	}
	if c.DBMaxConns != 20 || c.DBMinConns != 5 {
		t.Errorf("pool: max=%d min=%d", c.DBMaxConns, c.DBMinConns)
	}
	if !strings.Contains(c.FullUserAgent(), "Unmatched-Deck-Analyzer/") {
		t.Errorf("User-Agent должен называть программу: %q", c.FullUserAgent())
	}
}

func TestOverrides(t *testing.T) {
	c, err := FromEnv(envMap(map[string]string{
		"UMATCH_RATE":         "0.5",
		"UMATCH_DATA_DIR":     "/tmp/x",
		"UMATCH_HTTP_TIMEOUT": "30s",
		"UMATCH_CONTACT":      "me@example.org",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.RatePerSec != 0.5 || c.HTTPTimeout != 30*time.Second {
		t.Errorf("не применились переопределения: %+v", c)
	}
	if c.DatabaseURL == "" {
		t.Error("DatabaseURL не должен быть пустым")
	}
	if !strings.HasSuffix(c.FullUserAgent(), "contact: me@example.org") {
		t.Errorf("контакт не попал в User-Agent: %q", c.FullUserAgent())
	}
}

func TestRateLimitCap(t *testing.T) {
	for _, v := range []string{"0", "-1", "100", "abc"} {
		if _, err := FromEnv(envMap(map[string]string{"UMATCH_RATE": v})); err == nil {
			t.Errorf("UMATCH_RATE=%s должен быть отклонён", v)
		}
	}
}

func TestDatabaseURL(t *testing.T) {
	c, err := FromEnv(envMap(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.DatabaseURL == "" {
		t.Error("DatabaseURL не должен быть пустым")
	}
	if c.DBMaxConns != 20 || c.DBMinConns != 5 {
		t.Errorf("pool: max=%d min=%d", c.DBMaxConns, c.DBMinConns)
	}
}
