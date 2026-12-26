package report

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
)

func example(rows int) sheet {
	s := sheet{
		title: "Visitor register", about: []string{"1 January 2027 to 4 January 2027", "2 rows for Acme & Sons"},
		columns: []Column{{"visitor", "Visitor", Text, 4}, {"came", "Came in", Moment, 3}, {"late", "Minutes late", Number, 2}},
	}
	for range rows {
		s.rows = append(s.rows, []string{"मीरा नायर", "2027-01-04T10:05", "12"})
	}
	return s
}

func TestSpreadsheetsRunNothing(t *testing.T) {
	s := example(0)
	s.rows = [][]string{{`=HYPERLINK("http://bad.example")`, "2027-01-04T10:05", "0"}, {`O"Neil, <b>Jo</b>`, "", "3"}, {"-1+1", "", ""}, {"@SUM(A1)", "", ""}}
	file, err := s.csv()
	if err != nil {
		t.Fatal(err)
	}
	want := "\ufeffVisitor,Came in,Minutes late\r\n\"'=HYPERLINK(\"\"http://bad.example\"\")\",2027-01-04 10:05,0\r\n\"O\"\"Neil, <b>Jo</b>\",,3\r\n'-1+1,,\r\n'@SUM(A1),,\r\n"
	if string(file) != want {
		t.Errorf("CSV:\n%s\nwant\n%s", file, want)
	}
	if grid := parts(t, s)["xl/worksheets/sheet1.xml"]; strings.Contains(grid, "<f>") || !strings.Contains(grid, "O&#34;Neil, &lt;b&gt;Jo&lt;/b&gt;") {
		t.Errorf("sheet: %s", grid)
	}
}

// parts unpacks a workbook and checks that everything in it is well-formed.
func parts(t *testing.T, s sheet) map[string]string {
	t.Helper()
	file, err := s.xlsx()
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		all[f.Name] = string(data)
		for d := xml.NewDecoder(bytes.NewReader(data)); ; {
			if _, err := d.Token(); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				t.Fatalf("%s: %v", f.Name, err)
			}
		}
	}
	return all
}

func TestWorkbook(t *testing.T) {
	all := parts(t, example(2))
	grid := all["xl/worksheets/sheet1.xml"]
	// 4 January 2027 is day 46391 for a spreadsheet, and 10:05 is 0.420139 of it.
	for _, want := range []string{`<c r="B2" s="2"><v>46391.4201388889</v></c>`, `<c r="C3"><v>12</v></c>`, "मीरा नायर", `ref="A1:C3"`} {
		if !strings.Contains(grid, want) {
			t.Errorf("%s is not in %s", want, grid)
		}
	}
	if !strings.Contains(all["xl/worksheets/sheet2.xml"], "Acme &amp; Sons") {
		t.Error("the workbook does not say whose it is")
	}
	for column, want := range map[int]string{1: "A", 26: "Z", 27: "AA", 703: "AAA"} {
		if got := letters(column); got != want {
			t.Errorf("column %d is %s, want %s", column, got, want)
		}
	}
}

func TestPrintedReport(t *testing.T) {
	file := example(100).pdf()
	if !bytes.HasPrefix(file, []byte("%PDF-")) || !bytes.Contains(file, []byte("/Count 4 >>")) {
		t.Errorf("not a PDF of 4 pages: %s", file[:min(300, len(file))])
	}
}

func TestDefinitions(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range definitions {
		if seen[d.Key] || d.Title == "" || d.Description == "" || d.Filters == nil {
			t.Errorf("%s is incomplete or there twice", d.Key)
		}
		seen[d.Key] = true
		keys := map[string]bool{}
		for _, c := range d.columns {
			if keys[c.Key] || c.Width == 0 {
				t.Errorf("%s: column %s", d.Key, c.Key)
			}
			keys[c.Key] = true
		}
	}
}
