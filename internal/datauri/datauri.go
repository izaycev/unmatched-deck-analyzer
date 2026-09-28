// Package datauri вырезает встроенные картинки (data:…;base64,…) из ссылок и сырого JSON.
//
// Некоторые авторы вставляют картинки карт прямо в колоду, а не ссылкой. Одна такая картинка —
// сотни килобайт, и при полном сборе база выросла бы на гигабайты. Картинки проекту не нужны,
// поэтому вместо них остаётся заглушка с исходным размером: data:image/png;umatch-omitted=123456,
// Это по-прежнему корректный data URI (пустой), а остальной JSON не меняется ни на байт.
package datauri

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
)

// Marker — параметр заглушки, по нему видно, что содержимое вырезано.
const Marker = "umatch-omitted="

// MinRun — base64 короче этого в сыром JSON не трогаем: выигрыша нет.
const MinRun = 512

const maxHeader = 128

// Omit заменяет data URI заглушкой. Обычные ссылки и пустые строки возвращаются как есть.
func Omit(s string) string {
	if len(s) < 5 || !strings.EqualFold(s[:5], "data:") {
		return s
	}
	comma := strings.IndexByte(s, ',')
	header := ""
	if comma < 0 {
		comma = 4 // без запятой это не data URI; содержимое всё равно не храним
	} else {
		header = s[5:comma]
	}
	if strings.Contains(header, Marker) {
		return s
	}
	if len(header) > maxHeader || strings.ContainsAny(header, " \"<>\\") {
		header = ""
	}
	if i := strings.Index(strings.ToLower(header), ";base64"); i >= 0 {
		header = header[:i] + header[i+len(";base64"):]
	}
	return "data:" + header + ";" + Marker + strconv.Itoa(len(s)-comma-1) + ","
}

// Заголовок data URI с base64 внутри JSON. Слеш может быть экранирован (image\/png).
var headerRe = regexp.MustCompile(`(?i)data:([a-z0-9.+-]+(?:\\?/)[a-z0-9.+-]+(?:;[a-z0-9.+-]+=[a-z0-9.+-]+)*);base64,`)

// StripJSON вырезает содержимое base64 из data URI в сыром ответе.
// Меняются только символы base64 (и экранированные слеши внутри них), поэтому структура JSON
// и все остальные значения сохраняются. Возвращает результат и сколько байт вырезано.
// Если вырезать нечего, возвращается исходный срез.
func StripJSON(b []byte) ([]byte, int) {
	if !bytes.Contains(b, []byte(";base64,")) {
		return b, 0
	}
	locs := headerRe.FindAllSubmatchIndex(b, -1)
	if len(locs) == 0 {
		return b, 0
	}
	var out []byte
	last, removed := 0, 0
	for _, loc := range locs {
		start, end := loc[0], loc[1]
		if start < last {
			continue
		}
		run := base64Run(b[end:])
		if run < MinRun {
			continue
		}
		if out == nil {
			out = make([]byte, 0, len(b)/2)
		}
		out = append(out, b[last:start]...)
		out = append(out, "data:"...)
		out = append(out, b[loc[2]:loc[3]]...)
		out = append(out, ';')
		out = append(out, Marker...)
		out = strconv.AppendInt(out, int64(run), 10)
		out = append(out, ',')
		last = end + run
		removed += run
	}
	if out == nil {
		return b, 0
	}
	return append(out, b[last:]...), removed
}

// base64Run — длина подряд идущих символов base64 (в том числе \/ из JSON).
func base64Run(b []byte) int {
	i := 0
	for i < len(b) {
		c := b[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '+', c == '/', c == '=':
			i++
		case c == '\\' && i+1 < len(b) && b[i+1] == '/':
			i += 2
		default:
			return i
		}
	}
	return i
}
