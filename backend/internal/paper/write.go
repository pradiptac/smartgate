package paper

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"strings"
	"unicode/utf16"
)

// points is how many PDF units a millimetre has.
const points = 72 / 25.4

// PDF writes the page as a file with one page.
func (p *Page) PDF(title string) []byte { return PDF(title, p) }

// file collects the objects of a PDF. Each glyph is drawn once and then stamped wherever it
// is used, which keeps a long table small.
type file struct {
	objects []string
	glyphs  map[glyph]int
	names   strings.Builder
}

// add appends an object and returns its number.
func (f *file) add(object string) int {
	f.objects = append(f.objects, object)
	return len(f.objects)
}

func (f *file) stamp(g glyph) int {
	number, known := f.glyphs[g]
	if known {
		return number
	}
	if shape := g.outline(); len(shape) > 0 { // A space has none.
		var content bytes.Buffer
		drawPath(&content, shape)
		size := float64(g.face.Upem())
		number = f.add(stream(fmt.Sprintf("/Type /XObject /Subtype /Form /BBox [%.0f %.0f %.0f %.0f] /Filter /FlateDecode", -3*size, -3*size, 3*size, 3*size), packed(content.Bytes())))
		fmt.Fprintf(&f.names, "/X%d %d 0 R ", number, number)
	}
	f.glyphs[g] = number
	return number
}

func (f *file) picture(pic *picture) int {
	space := "/DeviceRGB"
	if pic.gray {
		space = "/DeviceGray"
	}
	number := f.add(stream(fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace %s /BitsPerComponent 8 /Filter /DCTDecode",
		pic.width, pic.height, space), pic.jpeg))
	fmt.Fprintf(&f.names, "/X%d %d 0 R ", number, number)
	return number
}

// PDF writes pages as one file.
func PDF(title string, pages ...*Page) []byte {
	const list, resources = 2, 4
	f := &file{glyphs: map[glyph]int{}, objects: []string{
		"<< /Type /Catalog /Pages 2 0 R /Lang (en) /ViewerPreferences << /DisplayDocTitle true >> >>", "",
		fmt.Sprintf("<< /Title <%s> /Producer (GatePass 360) >>", utf16Hex(title)), "",
	}}
	var kids strings.Builder
	for _, p := range pages {
		content := f.add(stream("/Filter /FlateDecode", packed(f.content(p))))
		fmt.Fprintf(&kids, "%d 0 R ", f.add(fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %.3f %.3f] /Contents %d 0 R /Resources %d 0 R >>",
			list, p.Width*points, p.Height*points, content, resources)))
	}
	f.objects[list-1] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.TrimSpace(kids.String()), len(pages))
	f.objects[resources-1] = fmt.Sprintf("<< /XObject << %s>> >>", f.names.String())

	var out bytes.Buffer
	out.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, len(f.objects))
	for i, object := range f.objects {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	table := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(f.objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info 3 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(f.objects)+1, table)
	return out.Bytes()
}

func stream(dictionary string, data []byte) string {
	return fmt.Sprintf("<< %s /Length %d >>\nstream\n%s\nendstream", dictionary, len(data), data)
}

func packed(data []byte) []byte {
	var out bytes.Buffer
	z := zlib.NewWriter(&out)
	_, _ = z.Write(data) // A bytes.Buffer takes everything.
	_ = z.Close()
	return out.Bytes()
}

// content is what a page shows.
func (f *file) content(p *Page) []byte {
	var content bytes.Buffer
	put := func(format string, values ...any) { fmt.Fprintf(&content, format, values...) }
	// PDF counts from the bottom left corner.
	put("%.5f 0 0 %.5f 0 %.3f cm\n", points, -points, p.Height*points)
	for _, d := range p.drawings {
		if pic := d.picture; pic != nil {
			put("q %.3f %.3f %.3f %.3f re W n ", pic.frame[0], pic.frame[1], pic.frame[2], pic.frame[3])
			put("%.3f 0 0 %.3f %.3f %.3f cm /X%d Do Q\n", pic.box[2], -pic.box[3], pic.box[0], pic.box[1]+pic.box[3], f.picture(pic))
			continue
		}
		put("%.3f %.3f %.3f rg\n", float64(d.color[0])/255, float64(d.color[1])/255, float64(d.color[2])/255)
		if d.line == nil {
			drawPath(&content, d.path)
			continue
		}
		d.line.place(d.at.x, d.at.y, func(g glyph, x, y, scale float64) {
			if number := f.stamp(g); number != 0 {
				put("q %.6f 0 0 %.6f %.3f %.3f cm /X%d Do Q\n", scale, -scale, x, y, number)
			}
		})
	}
	return content.Bytes()
}

func drawPath(out *bytes.Buffer, path []segment) {
	put := func(format string, values ...any) { fmt.Fprintf(out, format, values...) }
	for _, s := range path {
		switch s.op {
		case moveTo:
			put("%.3f %.3f m ", s.to.x, s.to.y)
		case lineTo:
			put("%.3f %.3f l ", s.to.x, s.to.y)
		case curveTo:
			put("%.3f %.3f %.3f %.3f %.3f %.3f c ", s.c1.x, s.c1.y, s.c2.x, s.c2.y, s.to.x, s.to.y)
		case closePath:
			put("h ")
		}
	}
	put("f\n")
}

func utf16Hex(text string) string {
	data := []byte{0xfe, 0xff}
	for _, unit := range utf16.Encode([]rune(text)) {
		data = append(data, byte(unit>>8), byte(unit&0xff))
	}
	return hex.EncodeToString(data)
}

// SVG writes the page as an image for a web page.
func (p *Page) SVG(title string) []byte {
	var out bytes.Buffer
	put := func(format string, values ...any) { fmt.Fprintf(&out, format, values...) }
	put(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.2f %.2f" width="%.2fmm" height="%.2fmm" role="img"><title>`, p.Width, p.Height, p.Width, p.Height)
	_ = xml.EscapeText(&out, []byte(title)) // A bytes.Buffer takes everything.
	put(`</title><rect width="100%%" height="100%%" fill="#fff"/>`)
	for i, d := range p.drawings {
		if pic := d.picture; pic != nil {
			put(`<clipPath id="c%d"><rect x="%.3f" y="%.3f" width="%.3f" height="%.3f"/></clipPath>`, i, pic.frame[0], pic.frame[1], pic.frame[2], pic.frame[3])
			put(`<image clip-path="url(#c%d)" x="%.3f" y="%.3f" width="%.3f" height="%.3f" href="data:image/jpeg;base64,%s"/>`,
				i, pic.box[0], pic.box[1], pic.box[2], pic.box[3], base64.StdEncoding.EncodeToString(pic.jpeg))
			continue
		}
		if d.line != nil {
			d.path = d.line.outline(d.at.x, d.at.y)
		}
		put(`<path fill="#%02x%02x%02x" d="`, d.color[0], d.color[1], d.color[2])
		for _, s := range d.path {
			switch s.op {
			case moveTo:
				put("M%.3f %.3f", s.to.x, s.to.y)
			case lineTo:
				put("L%.3f %.3f", s.to.x, s.to.y)
			case curveTo:
				put("C%.3f %.3f %.3f %.3f %.3f %.3f", s.c1.x, s.c1.y, s.c2.x, s.c2.y, s.to.x, s.to.y)
			case closePath:
				put("Z")
			}
		}
		put(`"/>`)
	}
	put(`</svg>`)
	return out.Bytes()
}
