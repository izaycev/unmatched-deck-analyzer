package export

import (
	"archive/zip"
	"context"
	"encoding/csv"
	"os"
	"path/filepath"
	"testing"

	"umatch/internal/results"
	"umatch/internal/testutil"
)

func TestExport(t *testing.T) {
	st := testutil.AnalyzedDB(t)
	ctx := context.Background()
	d, err := results.Load(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	files, err := Run(ctx, st, d, Options{OutDir: dir, CSV: true, XLSX: true})
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(files.XLSX)
	if err != nil {
		t.Fatalf("xlsx не открывается: %v", err)
	}
	sheets := 0
	for _, f := range zr.File {
		if filepath.Dir(f.Name) == "xl/worksheets" {
			sheets++
		}
	}
	_ = zr.Close()
	if sheets != 8 {
		t.Errorf("листов %d, ожидали 8", sheets)
	}
	for _, name := range []string{"decks", "cards", "metrics", "outliers", "versions", "quality"} {
		if files.Rows[name] == 0 {
			t.Errorf("лист %s пустой", name)
		}
	}
	if files.Rows["decks"] != len(d.Decks) {
		t.Errorf("decks: %d строк, колод %d", files.Rows["decks"], len(d.Decks))
	}
	f, err := os.Open(filepath.Join(dir, "csv", "decks.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatalf("CSV не читается: %v", err)
	}
	if len(rows) != len(d.Decks)+1 || rows[0][0] != "\ufeffid" {
		t.Errorf("CSV: %d строк, заголовок %q", len(rows), rows[0][0])
	}
}
