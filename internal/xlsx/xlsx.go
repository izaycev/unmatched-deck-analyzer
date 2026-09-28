// Package xlsx — минимальный потоковый писатель файлов Excel (.xlsx) без зависимостей:
// несколько листов, строки с числами и текстом, жирная закреплённая шапка, автофильтр,
// ширина столбцов. Этого достаточно для выгрузки результатов анализа.
package xlsx

import (
	"archive/zip"
	"bufio"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MaxRows — предел строк на листе Excel.
const MaxRows = 1_048_576

// maxCellText — предел длины текста в ячейке Excel.
const maxCellText = 32767

// Writer пишет книгу. Листы пишутся по очереди: NewSheet закрывает предыдущий.
type Writer struct {
	zw     *zip.Writer
	sheets []string
	cur    *Sheet
}

// New начинает книгу.
func New(w io.Writer) *Writer {
	return &Writer{zw: zip.NewWriter(w)}
}

// Sheet — открытый лист.
type Sheet struct {
	w      *bufio.Writer
	name   string
	row    int
	cols   int
	widths []float64
	header bool
}

// NewSheet начинает лист с шапкой (первая строка — жирная, закреплена, с автофильтром).
// widths — ширины столбцов в символах (0 — по умолчанию).
func (x *Writer) NewSheet(name string, header []string, widths []float64) (*Sheet, error) {
	if err := x.closeSheet(); err != nil {
		return nil, err
	}
	name = sheetName(name)
	x.sheets = append(x.sheets, name)
	f, err := x.zw.Create(fmt.Sprintf("xl/worksheets/sheet%d.xml", len(x.sheets)))
	if err != nil {
		return nil, err
	}
	s := &Sheet{w: bufio.NewWriterSize(f, 1<<16), name: name, cols: len(header), widths: widths, header: len(header) > 0}
	x.cur = s
	b := s.w
	_, _ = b.WriteString(xml.Header)
	_, _ = b.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`)
	if s.header {
		_, _ = b.WriteString(`<sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>`)
	}
	if len(widths) > 0 {
		_, _ = b.WriteString("<cols>")
		for i, wd := range widths {
			if wd > 0 {
				_, _ = fmt.Fprintf(b, `<col min="%d" max="%d" width="%.1f" customWidth="1"/>`, i+1, i+1, wd)
			}
		}
		_, _ = b.WriteString("</cols>")
	}
	_, _ = b.WriteString("<sheetData>")
	if s.header {
		vals := make([]any, len(header))
		for i, h := range header {
			vals[i] = h
		}
		if err := s.write(vals, 1); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Row добавляет строку. Значения: string, числа (int*, float*), bool, nil (пустая ячейка).
// NaN и бесконечности записываются пустыми ячейками.
func (s *Sheet) Row(vals ...any) error {
	return s.write(vals, 0)
}

// Rows — сколько строк записано (с шапкой).
func (s *Sheet) Rows() int { return s.row }

func (s *Sheet) write(vals []any, style int) error {
	if s.row >= MaxRows {
		return fmt.Errorf("лист %q: больше %d строк не помещается в Excel", s.name, MaxRows)
	}
	s.row++
	if len(vals) > s.cols {
		s.cols = len(vals)
	}
	b := s.w
	_, _ = fmt.Fprintf(b, `<row r="%d">`, s.row)
	for i, v := range vals {
		ref := colName(i) + strconv.Itoa(s.row)
		st := ""
		if style > 0 {
			st = fmt.Sprintf(` s="%d"`, style)
		}
		switch t := v.(type) {
		case nil:
			continue
		case string:
			if t == "" {
				continue
			}
			_, _ = fmt.Fprintf(b, `<c r="%s" t="inlineStr"%s><is><t xml:space="preserve">`, ref, st)
			writeEscaped(b, t)
			_, _ = b.WriteString("</t></is></c>")
		case bool:
			n := 0
			if t {
				n = 1
			}
			_, _ = fmt.Fprintf(b, `<c r="%s" t="b"%s><v>%d</v></c>`, ref, st, n)
		case int:
			_, _ = fmt.Fprintf(b, `<c r="%s"%s><v>%d</v></c>`, ref, st, t)
		case int64:
			_, _ = fmt.Fprintf(b, `<c r="%s"%s><v>%d</v></c>`, ref, st, t)
		case float64:
			if math.IsNaN(t) || math.IsInf(t, 0) {
				continue
			}
			_, _ = fmt.Fprintf(b, `<c r="%s"%s><v>%s</v></c>`, ref, st, strconv.FormatFloat(t, 'g', 10, 64))
		default:
			_, _ = fmt.Fprintf(b, `<c r="%s" t="inlineStr"%s><is><t xml:space="preserve">`, ref, st)
			writeEscaped(b, fmt.Sprint(t))
			_, _ = b.WriteString("</t></is></c>")
		}
	}
	_, _ = b.WriteString("</row>")
	return nil
}

func (x *Writer) closeSheet() error {
	s := x.cur
	if s == nil {
		return nil
	}
	x.cur = nil
	b := s.w
	_, _ = b.WriteString("</sheetData>")
	if s.header && s.row > 0 && s.cols > 0 {
		_, _ = fmt.Fprintf(b, `<autoFilter ref="A1:%s%d"/>`, colName(s.cols-1), s.row)
	}
	_, _ = b.WriteString("</worksheet>")
	return b.Flush()
}

// Close дописывает служебные части книги.
func (x *Writer) Close() error {
	if err := x.closeSheet(); err != nil {
		return err
	}
	if len(x.sheets) == 0 {
		return fmt.Errorf("в книге нет листов")
	}
	parts := map[string]string{
		"[Content_Types].xml":        contentTypes(len(x.sheets)),
		"_rels/.rels":                rootRels,
		"xl/workbook.xml":            workbook(x.sheets),
		"xl/_rels/workbook.xml.rels": workbookRels(len(x.sheets)),
		"xl/styles.xml":              styles,
	}
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/styles.xml"} {
		f, err := x.zw.Create(name)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(f, parts[name]); err != nil {
			return err
		}
	}
	return x.zw.Close()
}

// colName: 0 → A, 25 → Z, 26 → AA.
func colName(i int) string {
	s := ""
	for i >= 0 {
		s = string(rune('A'+i%26)) + s
		i = i/26 - 1
	}
	return s
}

// writeEscaped пишет текст для XML: экранирует спецсимволы, убирает запрещённые в XML
// управляющие символы и обрезает до предела Excel.
func writeEscaped(b *bufio.Writer, s string) {
	if utf8.RuneCountInString(s) > maxCellText {
		r := []rune(s)
		s = string(r[:maxCellText-1]) + "…"
	}
	for _, r := range s {
		switch {
		case r == '&':
			_, _ = b.WriteString("&amp;")
		case r == '<':
			_, _ = b.WriteString("&lt;")
		case r == '>':
			_, _ = b.WriteString("&gt;")
		case r == '\t' || r == '\n' || r == '\r':
			_, _ = b.WriteRune(r)
		case r < 0x20 || r == 0xFFFE || r == 0xFFFF || (r >= 0xD800 && r <= 0xDFFF):
			// недопустимо в XML 1.0 — пропускаем
		default:
			_, _ = b.WriteRune(r)
		}
	}
}

// sheetName: не длиннее 31 символа и без запрещённых символов.
func sheetName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]:*?/\`, r) {
			return '_'
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 31 {
		s = string(r[:31])
	}
	return s
}

func xmlAttr(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return strings.ReplaceAll(b.String(), `"`, "&quot;")
}

func contentTypes(n int) string {
	var b strings.Builder
	_, _ = b.WriteString(xml.Header)
	_, _ = b.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	_, _ = b.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`)
	_, _ = b.WriteString(`<Default Extension="xml" ContentType="application/xml"/>`)
	_, _ = b.WriteString(`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`)
	_, _ = b.WriteString(`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`)
	for i := 1; i <= n; i++ {
		_, _ = fmt.Fprintf(&b, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, i)
	}
	_, _ = b.WriteString(`</Types>`)
	return b.String()
}

const rootRels = xml.Header + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
	`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
	`</Relationships>`

func workbook(sheets []string) string {
	var b strings.Builder
	_, _ = b.WriteString(xml.Header)
	_, _ = b.WriteString(`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>`)
	for i, s := range sheets {
		_, _ = fmt.Fprintf(&b, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, xmlAttr(s), i+1, i+1)
	}
	_, _ = b.WriteString(`</sheets></workbook>`)
	return b.String()
}

func workbookRels(n int) string {
	var b strings.Builder
	_, _ = b.WriteString(xml.Header)
	_, _ = b.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i := 1; i <= n; i++ {
		_, _ = fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, i, i)
	}
	_, _ = fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`, n+1)
	_, _ = b.WriteString(`</Relationships>`)
	return b.String()
}

// styles: 0 — обычный, 1 — жирная шапка с заливкой.
const styles = xml.Header + `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
	`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>` +
	`<fills count="3"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill>` +
	`<fill><patternFill patternType="solid"><fgColor rgb="FFEDEDEA"/><bgColor indexed="64"/></patternFill></fill></fills>` +
	`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
	`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
	`<cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
	`<xf numFmtId="0" fontId="1" fillId="2" borderId="0" xfId="0" applyFont="1" applyFill="1"/></cellXfs>` +
	`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>` +
	`</styleSheet>`
