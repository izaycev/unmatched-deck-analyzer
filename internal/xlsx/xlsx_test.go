package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"strings"
	"testing"
)

func TestWorkbook(t *testing.T) {
	var buf bytes.Buffer
	x := New(&buf)
	s, err := x.NewSheet("decks", []string{"id", "name", "hp", "ok"}, []float64{10, 30})
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Row("pWdg", "Darth <Vader> & co\x00", 18, true)
	_ = s.Row("x", nil, math.NaN(), false)
	if _, err := x.NewSheet("very:long/sheet*name[with]bad?chars", []string{"a"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := x.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		files[f.Name] = string(b)
		// Каждая часть — корректный XML.
		dec := xml.NewDecoder(bytes.NewReader(b))
		for {
			if _, err := dec.Token(); err != nil {
				if !errors.Is(err, io.EOF) {
					t.Fatalf("%s: некорректный XML: %v", f.Name, err)
				}
				break
			}
		}
	}
	sheet := files["xl/worksheets/sheet1.xml"]
	for _, want := range []string{`Darth &lt;Vader&gt; &amp; co</t>`, `<c r="C2"><v>18</v></c>`, `<autoFilter ref="A1:D3"/>`, `state="frozen"`, `t="b"`} {
		if !strings.Contains(sheet, want) {
			t.Errorf("в листе нет %q", want)
		}
	}
	if strings.Contains(sheet, "\x00") || strings.Contains(sheet, `r="C3"`) {
		t.Error("управляющий символ или NaN попали в лист")
	}
	if !strings.Contains(files["xl/workbook.xml"], `name="very_long_sheet_name_with_bad_c"`) {
		t.Errorf("имя листа не очищено: %s", files["xl/workbook.xml"])
	}
	if colName(0) != "A" || colName(25) != "Z" || colName(26) != "AA" || colName(701) != "ZZ" {
		t.Error("colName")
	}
}
