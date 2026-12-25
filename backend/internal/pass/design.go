package pass

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/localtime"
	"github.com/pradiptac/smartgate/backend/internal/paper"
)

// Layout is what a tenant can choose about its passes and visitor cards. The rest is fixed,
// so that a design can never hide the name or make the code too small to scan.
type Layout struct {
	// Size is that of the visitor card: "card" is as large as a bank card, "label" is for
	// label printers.
	Size    string `json:"size"`
	Heading string `json:"heading"`
	// Color fills the band at the top. Empty means the brand colour of the tenant.
	Color     *string  `json:"color"`
	ShowPhoto bool     `json:"show_photo"`
	Details   []string `json:"details"`
	Note      *string  `json:"note"`
}

// Standard is the design of a tenant that has made none.
var Standard = Layout{Size: "card", Heading: "Visitor", ShowPhoto: true, Details: []string{"organization", "meeting_person", "valid_until"}}

const maxDetails = 4

var sizes = map[string][2]float64{"card": {54, 86}, "label": {62, 100}}

// details are the lines that a card can have, in the order in which it shows them.
var details = []struct {
	key, label string
	value      func(Facts) string
}{
	{"organization", "From", func(f Facts) string { return f.Organization }},
	{"meeting_person", "Visits", func(f Facts) string { return f.Host }},
	{"department", "Department", func(f Facts) string { return f.Department }},
	{"location", "Location", func(f Facts) string { return f.Location }},
	{"category", "Type", func(f Facts) string { return f.Category }},
	{"valid_until", "Until", func(f Facts) string { return localtime.Short(f.ValidUntil, f.Timezone) }},
}

func (l *Layout) check(problems apperr.Problems) {
	_, known := sizes[l.Size]
	problems.Check(known, "size", "Choose a size.")
	l.Heading = problems.Text("heading", l.Heading, 24)
	if l.Color != nil {
		_, ok := paper.ParseColor(*l.Color)
		problems.Check(ok, "color", "Enter a colour like #00604a.")
	}
	chosen := []string{}
	for _, d := range details {
		if slices.Contains(l.Details, d.key) {
			chosen = append(chosen, d.key)
		}
	}
	problems.Check(len(chosen) == len(l.Details), "details", "Choose from the list, each line once.")
	problems.Check(len(chosen) <= maxDetails, "details", fmt.Sprintf("Choose at most %d, or the card becomes too full.", maxDetails))
	l.Details = chosen
	l.Note = problems.OptionalText("note", l.Note, 120)
}

func readLayout(stored json.RawMessage) (Layout, error) {
	if stored == nil {
		return Standard, nil
	}
	var l Layout
	if err := json.Unmarshal(stored, &l); err != nil {
		return l, fmt.Errorf("decode layout: %w", err)
	}
	return l, nil
}

// Facts is what can be printed. It has no contact details and nothing from an identity document.
type Facts struct {
	Tenant       string
	BrandColor   string
	Number       string
	Link         string
	Name         string
	Organization string
	Host         string
	Department   string
	Category     string
	Location     string
	Address      []string
	Timezone     string
	Start        time.Time
	End          time.Time
	ValidUntil   time.Time
	// NeedsIdentity says that reception has not seen the identity document yet.
	NeedsIdentity bool
	// Photo is a JPEG file. It is only printed on a card, never on a pass.
	Photo []byte
}

var fallbackColor = paper.Color{0x00, 0x60, 0x4a}

func (l Layout) band(f Facts) (fill, text paper.Color) {
	fill = fallbackColor
	for _, choice := range []string{f.BrandColor, value(l.Color)} {
		if c, ok := paper.ParseColor(choice); ok {
			fill = c
		}
	}
	if contrast(fill, paper.White) >= 4.5 {
		return fill, paper.White
	}
	return fill, paper.Ink
}

// contrast is the ratio that WCAG defines.
func contrast(a, b paper.Color) float64 {
	light := func(c paper.Color) float64 {
		part := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*part(c[0]) + 0.7152*part(c[1]) + 0.0722*part(c[2])
	}
	x, y := light(a), light(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// Card draws the card that a visitor wears inside.
func Card(f Facts, l Layout) (*paper.Page, error) {
	size, ok := sizes[l.Size]
	if !ok {
		size = sizes["card"]
	}
	page := paper.New(size[0], size[1])
	u := size[0] / 54 // Everything grows with the card.
	const margin, inner = 4, 46
	fill, onFill := l.band(f)
	page.Rect(0, 0, size[0], 14.5*u, fill)
	text := func(y float64, content string, height float64, bold bool, limit int, c paper.Color) float64 {
		for _, line := range page.Lines(content, height*u, bold, inner*u, limit) {
			page.Text(margin*u, y*u, line, c)
			y += height * 1.18
		}
		return y
	}
	text(5.6, f.Tenant, 2.9, false, 1, onFill)
	text(11.6, l.Heading, 5.6, true, 1, onFill)

	const code = 27.0
	left := (54 - code) / 2
	if l.ShowPhoto && f.Photo != nil {
		left = 54 - margin - code + 2.6 // The quiet zone may reach into the margin.
		if err := page.Photo(margin*u, 17.5*u, 18*u, 22.5*u, f.Photo); err != nil {
			return nil, err
		}
	}
	if err := page.QR(left*u, 15.3*u, code*u, f.Link); err != nil {
		return nil, err
	}
	y := text(47.3, f.Name, 4.9, true, 2, paper.Ink) + 0.2
	for _, d := range details {
		if v := d.value(f); v != "" && slices.Contains(l.Details, d.key) {
			for _, line := range page.Lines(d.label, 2.6*u, false, 14*u, 1) {
				page.Text(margin*u, y*u, line, paper.Muted)
			}
			for _, line := range page.Lines(v, 2.7*u, true, 32*u, 1) {
				page.Text((margin+14)*u, y*u, line, paper.Ink)
			}
			y += 3.7
		}
	}
	text(77, value(l.Note), 2.3, false, 2, paper.Ink)
	text(83.4, f.Number, 2.7, true, 1, paper.Muted)
	return page, nil
}

// Sheet draws the pass that a visitor can save or print at home. It fits on a page of A6.
func Sheet(f Facts, l Layout) (*paper.Page, error) {
	page := paper.New(105, 148)
	const margin, inner = 9, 87
	fill, onFill := l.band(f)
	page.Rect(0, 0, page.Width, 23, fill)
	text := func(y float64, content string, size float64, bold bool, limit int, c paper.Color) float64 {
		for _, line := range page.Lines(content, size, bold, inner, limit) {
			page.Text(margin, y, line, c)
			y += size * 1.25
		}
		return y
	}
	text(9.4, f.Tenant, 4.2, false, 1, onFill)
	text(18, "Visitor pass", 7, true, 1, onFill)
	const code = 56.0
	if err := page.QR((page.Width-code)/2, 25, code, f.Link); err != nil {
		return nil, err
	}
	for _, line := range page.Lines(f.Number, 4, true, inner, 1) {
		page.Text((page.Width-line.Width)/2, 84, line, paper.Ink)
	}
	y := text(94, f.Name, 6.4, true, 2, paper.Ink)
	y = text(y-0.6, localtime.Span(f.Start, f.End, f.Timezone), 3.7, true, 2, paper.Ink)
	y = text(y+0.4, "Meeting "+f.Host, 3.7, false, 1, paper.Ink)
	place := strings.Join(append([]string{f.Location}, f.Address...), ", ")
	y = text(y, place, 3.7, false, 2, paper.Ink) + 1.4
	if f.NeedsIdentity {
		y = text(y, "Bring your identity document. Reception checks it before you go in.", 3.5, true, 2, paper.Ink) + 1
	}
	text(y, "Show this code at the gate. It lets one person in, once.", 3.3, false, 2, paper.Muted)
	return page, nil
}

func value(text *string) string {
	if text == nil {
		return ""
	}
	return *text
}
