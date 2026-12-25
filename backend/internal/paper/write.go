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
func (p *Page) PDF(title string) []byte {
	var content bytes.Buffer
	var images []*picture
	put := func(format string, values ...any) { fmt.Fprintf(&content, format, values...) }
	// PDF counts from the bottom left corner.
	put("%.5f 0 0 %.5f 0 %.3f cm\n", points, -points, p.Height*points)
	for _, d := range p.drawings {
		if pic := d.picture; pic != nil {
			put("q %.3f %.3f %.3f %.3f re W n ", pic.frame[0], pic.frame[1], pic.frame[2], pic.frame[3])
			put("%.3f 0 0 %.3f %.3f %.3f cm /P%d Do Q\n", pic.box[2], -pic.box[3], pic.box[0], pic.box[1]+pic.box[3], len(images))
			images = append(images, pic)
			continue
		}
		put("%.3f %.3f %.3f rg\n", float64(d.color[0])/255, float64(d.color[1])/255, float64(d.color[2])/255)
		for _, s := range d.path {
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

	var packed bytes.Buffer
	z := zlib.NewWriter(&packed)
	_, _ = z.Write(content.Bytes()) // A bytes.Buffer takes everything.
	_ = z.Close()

	const firstImage = 6
	var names strings.Builder
	for i := range images {
		fmt.Fprintf(&names, "/P%d %d 0 R ", i, firstImage+i)
	}
	stream := func(dictionary string, data []byte) string {
		return fmt.Sprintf("<< %s /Length %d >>\nstream\n%s\nendstream", dictionary, len(data), data)
	}
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R /Lang (en) /ViewerPreferences << /DisplayDocTitle true >> >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.3f %.3f] /Contents 4 0 R /Resources << /XObject << %s>> >> >>",
			p.Width*points, p.Height*points, names.String()),
		stream("/Filter /FlateDecode", packed.Bytes()),
		fmt.Sprintf("<< /Title <%s> /Producer (GatePass 360) >>", utf16Hex(title)),
	}
	for _, pic := range images {
		space := "/DeviceRGB"
		if pic.gray {
			space = "/DeviceGray"
		}
		objects = append(objects, stream(fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace %s /BitsPerComponent 8 /Filter /DCTDecode",
			pic.width, pic.height, space), pic.jpeg))
	}

	var out bytes.Buffer
	out.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	table := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info 5 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, table)
	return out.Bytes()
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
