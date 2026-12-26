// Package paper draws a printed page, such as a pass or a visitor card, and writes it as
// PDF or SVG. Text is drawn as shapes: every script looks the same on every printer, and
// no font travels with the file.
package paper

import (
	"bytes"
	"errors"
	"fmt"
	"image/color"
	"image/jpeg"

	"rsc.io/qr"
)

// Color is red, green and blue.
type Color [3]uint8

// ParseColor reads #rrggbb.
func ParseColor(text string) (c Color, ok bool) {
	n, err := fmt.Sscanf(text, "#%02x%02x%02x", &c[0], &c[1], &c[2])
	return c, err == nil && n == 3 && len(text) == 7
}

// Colors that every design uses.
var (
	White = Color{255, 255, 255}
	Ink   = Color{0x16, 0x26, 0x2b}
	Muted = Color{0x4c, 0x5f, 0x65}
)

type point struct{ x, y float64 }

func (p point) toward(q point, part float64) point {
	return point{p.x + (q.x-p.x)*part, p.y + (q.y-p.y)*part}
}

const (
	moveTo = iota
	lineTo
	curveTo
	closePath
)

type segment struct {
	op         int
	c1, c2, to point
}

type picture struct {
	jpeg []byte
	// The picture covers frame; what sticks out is cut off.
	frame, box    [4]float64
	width, height int
	gray          bool
}

type drawing struct {
	color Color
	path  []segment
	// line is a line of text whose baseline starts at the point at.
	line    *Line
	at      point
	picture *picture
}

// Page is one page. Lengths are millimetres from the top left corner. A Page must not be
// used by several goroutines at once.
type Page struct {
	Width, Height float64
	drawings      []drawing
	text          *typesetter
}

// New returns an empty page.
func New(width, height float64) *Page {
	return &Page{Width: width, Height: height, text: newTypesetter()}
}

// Next returns another empty page of the same size.
func (p *Page) Next() *Page { return &Page{Width: p.Width, Height: p.Height, text: p.text} }

// Rect fills a rectangle.
func (p *Page) Rect(x, y, width, height float64, c Color) {
	p.drawings = append(p.drawings, drawing{color: c, path: rect(x, y, width, height)})
}

func rect(x, y, width, height float64) []segment {
	return []segment{
		{op: moveTo, to: point{x, y}}, {op: lineTo, to: point{x + width, y}}, {op: lineTo, to: point{x + width, y + height}},
		{op: lineTo, to: point{x, y + height}}, {op: closePath},
	}
}

// Lines breaks text into at most limit lines of the given width. The size is the font size.
func (p *Page) Lines(text string, size float64, bold bool, width float64, limit int) []Line {
	return p.text.lines(text, size, bold, width, limit)
}

// Text draws a line with its baseline at y.
func (p *Page) Text(x, y float64, l Line, c Color) {
	p.drawings = append(p.drawings, drawing{color: c, line: &l, at: point{x, y}})
}

// QuietZone is the white space that a QR code needs on each side, in modules.
const QuietZone = 4

// QR draws a QR code. The square includes the quiet zone.
func (p *Page) QR(x, y, size float64, content string) error {
	code, err := qr.Encode(content, qr.M)
	if err != nil {
		return fmt.Errorf("encode QR: %w", err)
	}
	p.Rect(x, y, size, size, White)
	module := size / float64(code.Size+2*QuietZone)
	var path []segment
	for row := range code.Size {
		for start := 0; start < code.Size; start++ {
			end := start
			for end < code.Size && code.Black(end, row) {
				end++
			}
			if end > start { // One bar for neighbouring modules leaves no gaps between them.
				path = append(path, rect(x+float64(start+QuietZone)*module, y+float64(row+QuietZone)*module, float64(end-start)*module, module)...)
				start = end
			}
		}
	}
	p.drawings = append(p.drawings, drawing{path: path})
	return nil
}

// Photo draws a JPEG so that it covers a rectangle.
func (p *Page) Photo(x, y, width, height float64, file []byte) error {
	config, err := jpeg.DecodeConfig(bytes.NewReader(file))
	if err != nil {
		return fmt.Errorf("read photo: %w", err)
	}
	if config.Width == 0 || config.Height == 0 {
		return errors.New("the photo is empty")
	}
	w, h := float64(config.Width), float64(config.Height)
	scale := max(width/w, height/h)
	pic := &picture{jpeg: file, width: config.Width, height: config.Height, frame: [4]float64{x, y, width, height}}
	pic.box = [4]float64{x + (width-w*scale)/2, y + (height-h*scale)/2, w * scale, h * scale}
	pic.gray = config.ColorModel == color.GrayModel
	p.drawings = append(p.drawings, drawing{picture: pic})
	return nil
}
