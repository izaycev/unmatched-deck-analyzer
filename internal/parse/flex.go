package parse

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// Поля в колодах заполняются вручную через редактор, поэтому типы бывают разными:
// число, строка с числом, пустая строка, null. Эти типы принимают всё это без ошибок.

// flexInt — целое число, строка с числом или null. Нечисловая строка сохраняется в Raw.
type flexInt struct {
	V   *int
	Raw string
}

func (f *flexInt) UnmarshalJSON(b []byte) error {
	s := string(bytes.TrimSpace(b))
	if s == "null" || s == "" {
		return nil
	}
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		f.set(n)
		return nil
	}
	var str string
	if err := json.Unmarshal(b, &str); err != nil {
		f.Raw = s // bool, объект — оставляем как есть
		return nil
	}
	str = strings.TrimSpace(str)
	if str == "" {
		return nil
	}
	if n, err := strconv.ParseFloat(strings.ReplaceAll(str, ",", "."), 64); err == nil {
		f.set(n)
		return nil
	}
	f.Raw = str
	return nil
}

func (f *flexInt) set(n float64) {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return
	}
	i := int(math.Round(n))
	f.V = &i
}

// flexBool — true/false, строка "true"/"1", число или null.
type flexBool bool

func (f *flexBool) UnmarshalJSON(b []byte) error {
	s := strings.ToLower(strings.Trim(string(bytes.TrimSpace(b)), `"`))
	switch s {
	case "true", "1", "yes", "ranged":
		*f = true
	default:
		*f = false
	}
	return nil
}

// flexString — строка, число или null.
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	s := bytes.TrimSpace(b)
	if len(s) == 0 || string(s) == "null" {
		*f = ""
		return nil
	}
	if s[0] == '"' {
		var str string
		if err := json.Unmarshal(s, &str); err != nil {
			return err
		}
		*f = flexString(str)
		return nil
	}
	*f = flexString(s)
	return nil
}

// tagList — теги: массив объектов {name, slug} или массив строк.
type tagList []apiTag

type apiTag struct {
	Name string
	Slug string
}

func (t *tagList) UnmarshalJSON(b []byte) error {
	var raw []json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		*t = nil
		return nil //nolint:nilerr // нестандартные теги не должны ломать разбор колоды
	}
	out := make(tagList, 0, len(raw))
	for _, r := range raw {
		var obj struct {
			Name flexString `json:"name"`
			Slug flexString `json:"slug"`
		}
		if err := json.Unmarshal(r, &obj); err == nil && (obj.Name != "" || obj.Slug != "") {
			out = append(out, apiTag{Name: string(obj.Name), Slug: string(obj.Slug)})
			continue
		}
		var s string
		if err := json.Unmarshal(r, &s); err == nil && s != "" {
			out = append(out, apiTag{Name: s, Slug: s})
		}
	}
	*t = out
	return nil
}
