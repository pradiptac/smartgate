package report

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/pradiptac/smartgate/backend/internal/paper"
)

// sheet is a report on its way into a file.
type sheet struct {
	title   string
	about   []string
	columns []Column
	rows    [][]string
}

// shown is how a file writes a moment for people.
func shown(kind Kind, cell string) string {
	if kind == Moment {
		return strings.Replace(cell, "T", " ", 1)
	}
	return cell
}

// Harmless keeps a spreadsheet from running text that a visitor typed as a formula.
func Harmless(cell string) string {
	if cell != "" && strings.ContainsRune("=+-@\t\r", rune(cell[0])) {
		return "'" + cell
	}
	return cell
}

func (s sheet) csv() ([]byte, error) {
	var out bytes.Buffer
	out.WriteString("\ufeff") // Without it, Excel guesses the wrong encoding.
	w := csv.NewWriter(&out)
	w.UseCRLF = true
	line := make([]string, len(s.columns))
	for i, c := range s.columns {
		line[i] = c.Label
	}
	_ = w.Write(line) // The error stays in w.
	for _, row := range s.rows {
		for i, cell := range row {
			line[i] = Harmless(shown(s.columns[i].Kind, cell))
		}
		_ = w.Write(line)
	}
	w.Flush()
	return out.Bytes(), w.Error()
}

const (
	sheetSpace = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"`
	linkSpace  = `xmlns="http://schemas.openxmlformats.org/package/2006/relationships"`
	linkType   = `http://schemas.openxmlformats.org/officeDocument/2006/relationships/`
	bookType   = `application/vnd.openxmlformats-officedocument.spreadsheetml.`
	xmlStart   = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
)

// Cell styles, by their place in the list of styles.
const (
	plain = iota
	heading
	dated
	wrapped
)

// xlsx writes a workbook: the report, and a sheet about where it came from.
func (s sheet) xlsx() ([]byte, error) {
	files := [][2]string{
		{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="` + bookType + `sheet.main+xml"/><Override PartName="/xl/styles.xml" ContentType="` + bookType + `styles+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="` + bookType + `worksheet+xml"/><Override PartName="/xl/worksheets/sheet2.xml" ContentType="` + bookType + `worksheet+xml"/></Types>`},
		{"_rels/.rels", `<Relationships ` + linkSpace + `><Relationship Id="rId1" Type="` + linkType + `officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", `<workbook ` + sheetSpace + ` xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>` +
			`<sheet name="Report" sheetId="1" r:id="rId1"/><sheet name="About" sheetId="2" r:id="rId2"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<Relationships ` + linkSpace + `><Relationship Id="rId1" Type="` + linkType + `worksheet" Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Type="` + linkType + `worksheet" Target="worksheets/sheet2.xml"/><Relationship Id="rId3" Type="` + linkType + `styles" Target="styles.xml"/></Relationships>`},
		{"xl/styles.xml", `<styleSheet ` + sheetSpace + `><numFmts count="1"><numFmt numFmtId="164" formatCode="yyyy\-mm\-dd\ hh:mm"/></numFmts>` +
			`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>` +
			`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
			`<borders count="1"><border/></borders><cellStyleXfs count="1"><xf/></cellStyleXfs><cellXfs count="4"><xf xfId="0"/><xf fontId="1" applyFont="1" xfId="0"/>` +
			`<xf numFmtId="164" applyNumberFormat="1" xfId="0"/><xf applyAlignment="1" xfId="0"><alignment vertical="top" wrapText="1"/></xf></cellXfs></styleSheet>`},
		{"xl/worksheets/sheet1.xml", s.grid()},
		{"xl/worksheets/sheet2.xml", s.origin()},
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, f := range files {
		w, err := z.Create(f[0])
		if err != nil {
			return nil, fmt.Errorf("write workbook: %w", err)
		}
		if _, err := w.Write([]byte(xmlStart + f[1])); err != nil {
			return nil, fmt.Errorf("write workbook: %w", err)
		}
	}
	if err := z.Close(); err != nil {
		return nil, fmt.Errorf("write workbook: %w", err)
	}
	return out.Bytes(), nil
}

func (s sheet) grid() string {
	var out strings.Builder
	last := fmt.Sprintf("%s%d", letters(len(s.columns)), len(s.rows)+1)
	out.WriteString(`<worksheet ` + sheetSpace + `><sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" state="frozen"/></sheetView></sheetViews><cols>`)
	for i, c := range s.columns {
		fmt.Fprintf(&out, `<col min="%d" max="%d" width="%.0f" customWidth="1"/>`, i+1, i+1, max(12, c.Width*6))
	}
	out.WriteString(`</cols><sheetData><row r="1">`)
	for i, c := range s.columns {
		written(&out, i, 1, heading, c.Label)
	}
	out.WriteString(`</row>`)
	for n, row := range s.rows {
		fmt.Fprintf(&out, `<row r="%d">`, n+2)
		for i, cell := range row {
			switch at := fmt.Sprintf("%s%d", letters(i+1), n+2); {
			case cell == "":
			case s.columns[i].Kind == Number:
				fmt.Fprintf(&out, `<c r="%s"><v>%s</v></c>`, at, cell)
			case s.columns[i].Kind == Moment:
				fmt.Fprintf(&out, `<c r="%s" s="%d"><v>%s</v></c>`, at, dated, serial(cell))
			default:
				written(&out, i, n+2, plain, cell)
			}
		}
		out.WriteString(`</row>`)
	}
	fmt.Fprintf(&out, `</sheetData><autoFilter ref="A1:%s"/></worksheet>`, last)
	return out.String()
}

func (s sheet) origin() string {
	var out strings.Builder
	out.WriteString(`<worksheet ` + sheetSpace + `><cols><col min="1" max="1" width="90" customWidth="1"/></cols><sheetData>`)
	for i, line := range append([]string{s.title}, s.about...) {
		fmt.Fprintf(&out, `<row r="%d">`, i+1)
		written(&out, 0, i+1, map[bool]int{true: heading, false: wrapped}[i == 0], line)
		out.WriteString(`</row>`)
	}
	out.WriteString(`</sheetData></worksheet>`)
	return out.String()
}

// written adds a cell of text. Text in a cell of its own type never counts as a formula.
func written(out *strings.Builder, column, row, style int, text string) {
	fmt.Fprintf(out, `<c r="%s%d" s="%d" t="inlineStr"><is><t xml:space="preserve">`, letters(column+1), row, style)
	_ = xml.EscapeText(out, []byte(text)) // A strings.Builder takes everything.
	out.WriteString(`</t></is></c>`)
}

// letters is the name of a column: 1 is A and 27 is AA.
func letters(column int) string {
	name := ""
	for ; column > 0; column = (column - 1) / 26 {
		name = string(rune('A'+(column-1)%26)) + name
	}
	return name
}

// serial is a moment as spreadsheets count it: days since the end of 1899.
func serial(cell string) string {
	at, err := time.Parse(momentFormat, cell)
	if err != nil {
		return "0"
	}
	minutes := math.Round(at.Sub(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)).Minutes())
	return fmt.Sprintf("%.10f", minutes/(24*60))
}

// Sizes on paper, in millimetres.
const (
	pageWidth, pageHeight = 297, 210
	margin                = 12
	gap                   = 2
	small                 = 2.4
	lineHeight            = 3
)

func (s sheet) pdf() []byte {
	share := 0.0
	for _, c := range s.columns {
		share += c.Width
	}
	unit := (pageWidth - 2*margin) / share
	first := paper.New(pageWidth, pageHeight)
	pages := []*paper.Page{first}
	page, y := first, float64(margin)+5
	write := func(line string, size float64, bold bool, color paper.Color) {
		for _, l := range page.Lines(line, size, bold, pageWidth-2*margin, 1) {
			page.Text(margin, y, l, color)
		}
	}
	write(s.title, 6, true, paper.Ink)
	y += 2
	for _, line := range s.about {
		y += 4.5
		write(line, 3, false, paper.Muted)
	}
	y += 5

	// drawn puts a row on the page, or starts a new one if it does not fit.
	drawn := func(cells []string, bold bool) bool {
		lines, height := make([][]paper.Line, len(cells)), 1
		for i, cell := range cells {
			if cell != "" {
				lines[i] = page.Lines(cell, small, bold, s.columns[i].Width*unit-gap, 4)
			}
			height = max(height, len(lines[i]))
		}
		full := float64(height)*lineHeight + 2.2
		if y+full > pageHeight-margin-5 {
			return false
		}
		x := float64(margin)
		for i, cell := range lines {
			for n, l := range cell {
				page.Text(x, y+3+float64(n)*lineHeight, l, paper.Ink)
			}
			x += s.columns[i].Width * unit
		}
		y += full
		page.Rect(margin, y-0.5, pageWidth-2*margin, 0.15, paper.Muted)
		return true
	}
	labels := make([]string, len(s.columns))
	for i, c := range s.columns {
		labels[i] = c.Label
	}
	drawn(labels, true)
	for _, row := range s.rows {
		cells := make([]string, len(row))
		for i, cell := range row {
			cells[i] = shown(s.columns[i].Kind, cell)
		}
		if !drawn(cells, false) {
			page, y = first.Next(), margin
			pages = append(pages, page)
			drawn(labels, true)
			drawn(cells, false)
		}
	}
	for i, p := range pages {
		for _, l := range p.Lines(fmt.Sprintf("%s. Page %d of %d", s.title, i+1, len(pages)), small, false, 200, 1) {
			p.Text(margin, pageHeight-margin, l, paper.Muted)
		}
	}
	return paper.PDF(s.title, pages...)
}
