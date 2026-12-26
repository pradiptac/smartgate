package paper

import (
	"bytes"
	"embed"
	"fmt"
	"slices"
	"sync"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"
)

// Archivo is the typeface of the web apps. The Noto fonts cover the scripts of India, and
// Arabic, Greek and Cyrillic. Characters of other scripts are drawn as empty boxes.
//
//go:embed fonts/*.ttf
var fontFiles embed.FS

const (
	regular = "Archivo_400Regular.ttf"
	bold    = "Archivo_600SemiBold.ttf"
)

var others = []string{
	"NotoSansDevanagari_500Medium.ttf", "NotoSansBengali_500Medium.ttf", "NotoSansGujarati_500Medium.ttf", "NotoSansGurmukhi_500Medium.ttf",
	"NotoSansKannada_500Medium.ttf", "NotoSansMalayalam_500Medium.ttf", "NotoSansOriya_500Medium.ttf", "NotoSansTamil_500Medium.ttf",
	"NotoSansTelugu_500Medium.ttf", "NotoSansArabic_500Medium.ttf", "NotoSans_500Medium.ttf",
}

var loadFonts = sync.OnceValue(func() map[string]*font.Font {
	fonts := map[string]*font.Font{}
	for _, name := range append([]string{regular, bold}, others...) {
		data, err := fontFiles.ReadFile("fonts/" + name)
		if err != nil {
			panic(fmt.Sprintf("font %s: %v", name, err)) // It is part of the program.
		}
		face, err := font.ParseTTF(bytes.NewReader(data))
		if err != nil {
			panic(fmt.Sprintf("font %s: %v", name, err))
		}
		fonts[name] = face.Font
	}
	return fonts
})

// typesetter turns text into glyphs. It is not safe for concurrent use.
type typesetter struct {
	shaper shaping.HarfbuzzShaper
	split  shaping.Segmenter
	wrap   shaping.LineWrapper
	faces  map[string]*font.Face
}

func newTypesetter() *typesetter {
	t := &typesetter{faces: map[string]*font.Face{}}
	for name, f := range loadFonts() {
		t.faces[name] = font.NewFace(f)
	}
	return t
}

// choice picks a font for each character: Archivo if it can.
type choice struct {
	first *font.Face
	rest  []*font.Face
}

func (c choice) ResolveFace(r rune) *font.Face {
	for _, f := range append([]*font.Face{c.first}, c.rest...) {
		if _, ok := f.NominalGlyph(r); ok {
			return f
		}
	}
	return c.first
}

// unit is the size at which text is measured. Lines are scaled when they are drawn.
const unit = 1000

// Line is one line of text, ready to be drawn.
type Line struct {
	runs []shaping.Output
	// Width is the width of the line in millimetres.
	Width float64
	size  float64
}

// lines breaks text into at most limit lines. What does not fit ends in an ellipsis.
func (t *typesetter) lines(text string, size float64, heavy bool, width float64, limit int) []Line {
	fonts := choice{first: t.faces[regular]}
	if heavy {
		fonts.first = t.faces[bold]
	}
	for _, name := range others {
		fonts.rest = append(fonts.rest, t.faces[name])
	}
	shape := func(text []rune) []shaping.Output {
		var runs []shaping.Output
		for _, in := range t.split.Split(shaping.Input{Text: text, RunEnd: len(text), Direction: di.DirectionLTR, Size: fixed.I(unit), Language: "en"}, fonts) {
			runs = append(runs, t.shaper.Shape(in))
		}
		return runs
	}
	runes := []rune(text)
	if len(runes) == 0 {
		return nil
	}
	config := shaping.WrapConfig{Direction: di.DirectionLTR, TruncateAfterLines: limit, Truncator: shape([]rune("…"))[0]}
	wrapped, _ := t.wrap.WrapParagraphF(config, fixed.Int26_6(width/size*unit*64), runes, shaping.NewSliceIterator(shape(runes)))
	out := make([]Line, len(wrapped))
	for i, runs := range wrapped {
		// The wrapper reuses its memory for the next text.
		out[i] = Line{runs: slices.Clone(runs), size: size}
		slices.SortFunc(out[i].runs, func(a, b shaping.Output) int { return int(a.VisualIndex - b.VisualIndex) })
		for j := range out[i].runs {
			out[i].runs[j].Glyphs = slices.Clone(out[i].runs[j].Glyphs)
			out[i].Width += float64(out[i].runs[j].Advance) / 64 / unit * size
		}
	}
	return out
}

// glyph is one shape of a font. Its outline is in the units of the font, which count upwards.
type glyph struct {
	face *font.Face
	id   font.GID
}

func (g glyph) outline() []segment {
	var out []segment
	shape, _ := g.face.GlyphDataOutline(g.id)
	at := func(p opentype.SegmentPoint) point { return point{float64(p.X), float64(p.Y)} }
	var last point
	for i, s := range shape.Segments {
		a, b, c := at(s.Args[0]), at(s.Args[1]), at(s.Args[2])
		switch s.Op {
		case opentype.SegmentOpMoveTo:
			if i > 0 {
				out = append(out, segment{op: closePath})
			}
			out, last = append(out, segment{op: moveTo, to: a}), a
		case opentype.SegmentOpLineTo:
			out, last = append(out, segment{op: lineTo, to: a}), a
		case opentype.SegmentOpQuadTo:
			// PDF only knows cubic curves.
			out = append(out, segment{op: curveTo, c1: last.toward(a, 2.0/3), c2: b.toward(a, 2.0/3), to: b})
			last = b
		case opentype.SegmentOpCubeTo:
			out, last = append(out, segment{op: curveTo, c1: a, c2: b, to: c}), c
		}
	}
	if len(shape.Segments) > 0 {
		out = append(out, segment{op: closePath})
	}
	return out
}

// place calls put for every glyph of a line whose baseline starts at x, y. The scale leads
// from the units of the font to millimetres.
func (l Line) place(x, y float64, put func(g glyph, x, y, scale float64)) {
	for _, run := range l.runs {
		scale := l.size / float64(run.Face.Upem())
		for _, g := range run.Glyphs {
			put(glyph{run.Face, g.GlyphID}, x+l.em(g.XOffset), y-l.em(g.YOffset), scale)
			x += l.em(g.Advance)
		}
	}
}

// outline returns the shape of a whole line.
func (l Line) outline(x, y float64) []segment {
	var out []segment
	l.place(x, y, func(g glyph, x, y, scale float64) {
		at := func(p point) point { return point{x + p.x*scale, y - p.y*scale} }
		for _, s := range g.outline() {
			out = append(out, segment{op: s.op, c1: at(s.c1), c2: at(s.c2), to: at(s.to)})
		}
	})
	return out
}

func (l Line) em(v fixed.Int26_6) float64 { return float64(v) / 64 / unit * l.size }
