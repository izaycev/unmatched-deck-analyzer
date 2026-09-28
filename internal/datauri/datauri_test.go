package datauri

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOmit(t *testing.T) {
	b64 := strings.Repeat("QUJD", 100)
	cases := map[string]string{
		"":                                    "",
		"https://example.com/a.png":           "https://example.com/a.png",
		"data:image/jpeg;base64," + b64:       "data:image/jpeg;umatch-omitted=400,",
		"DATA:image/png;BASE64,AAAA":          "data:image/png;umatch-omitted=4,",
		"data:image/svg+xml;utf8,<svg></svg>": "data:image/svg+xml;utf8;umatch-omitted=11,",
		"data:image/png;umatch-omitted=5,":    "data:image/png;umatch-omitted=5,",
		"data:garbage":                        "data:;umatch-omitted=7,",
	}
	for in, want := range cases {
		if got := Omit(in); got != want {
			t.Errorf("Omit(%.40q) = %q, ждали %q", in, got, want)
		}
	}
}

func TestStripJSON(t *testing.T) {
	long := strings.Repeat("iVBORw0KGgo+/=", 100) // 1400 символов
	body := `{"name":"Deck","cards":[{"imageUrl":"data:image/png;base64,` + long + `","title":"A"},` +
		`{"imageUrl":"data:image\/jpeg;base64,` + strings.Repeat(`ab\/cd`, 200) + `"},` +
		`{"imageUrl":"data:image/png;base64,QUJD"},` +
		`{"text":"<img src=\"data:image/gif;base64,` + long + `\">"},` +
		`{"imageUrl":"https://i.imgur.com/x.png"}]}`
	out, removed := StripJSON([]byte(body))
	if removed != 1400+1200+1400 {
		t.Errorf("вырезано %d байт", removed)
	}
	var v any
	if err := json.Unmarshal(out, &v); err != nil {
		t.Fatalf("после вырезания JSON сломан: %v\n%s", err, out)
	}
	s := string(out)
	for _, want := range []string{
		`"imageUrl":"data:image/png;umatch-omitted=1400,"`,
		`"imageUrl":"data:image\/jpeg;umatch-omitted=1200,"`,
		`"data:image/png;base64,QUJD"`, // короткое не трогаем
		`src=\"data:image/gif;umatch-omitted=1400,\"`,
		`"https://i.imgur.com/x.png"`, `"title":"A"`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("нет %s в %s", want, s)
		}
	}
	// Повторный проход ничего не меняет.
	if again, n := StripJSON(out); n != 0 || string(again) != s {
		t.Error("повторное вырезание изменило данные")
	}
	// Без картинок возвращается тот же срез.
	plain := []byte(`{"a":"b"}`)
	if got, n := StripJSON(plain); n != 0 || &got[0] != &plain[0] {
		t.Error("без картинок данные скопированы")
	}
}
