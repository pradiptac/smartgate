package pass

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/pradiptac/smartgate/backend/internal/paper"
)

func sample(t *testing.T) Facts {
	t.Helper()
	face := image.NewRGBA(image.Rect(0, 0, 300, 400))
	for x := range 300 {
		for y := range 400 {
			face.Set(x, y, color.RGBA{uint8(x / 2), 120, uint8(y / 2), 255})
		}
	}
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, face, nil); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 28, 4, 30, 0, 0, time.UTC)
	return Facts{
		Tenant: "Acme Industries", Number: "7K3M-9QXT", Link: "https://visit.example.com/p#" + strings.Repeat("a", 76), Name: "श्रीमती क्षितिज त्रिपाठी Tara Bose",
		Organization: "Blue Tools and Machinery Private Limited", Host: "Ravi Menon", Department: "Production", Category: "Contractor",
		Location: "Pune plant", Address: []string{"Plot 14, MIDC Bhosari", "Pune 411026"}, Timezone: "Asia/Kolkata",
		Start: start, End: start.Add(time.Hour), ValidUntil: start.Add(90 * time.Minute), NeedsIdentity: true, Photo: photo.Bytes(),
	}
}

// TestDesigns writes the files to GATEPASS_DESIGNS, if it is set, for people to look at.
func TestDesigns(t *testing.T) {
	t.Parallel()
	note := "Wear this card where it can be seen. Give it back when you leave."
	yellow := "#f5b400"
	full := Layout{Size: "label", Heading: "Contractor", Color: &yellow, Details: []string{"organization", "meeting_person", "location", "valid_until"}, Note: &note}
	f := sample(t)
	for name, draw := range map[string]func() (*paper.Page, error){
		"card":  func() (*paper.Page, error) { return Card(f, Standard) },
		"label": func() (*paper.Page, error) { return Card(f, full) },
		"sheet": func() (*paper.Page, error) { return Sheet(f, Standard) },
	} {
		page, err := draw()
		if err != nil {
			t.Fatal(err)
		}
		pdf, svg := page.PDF("Visitor pass"), page.SVG("Visitor pass")
		if !bytes.HasPrefix(pdf, []byte("%PDF-1.7")) || !bytes.HasSuffix(pdf, []byte("%%EOF\n")) || !bytes.HasSuffix(svg, []byte("</svg>")) {
			t.Errorf("%s is not complete", name)
		}
		if folder := os.Getenv("GATEPASS_DESIGNS"); folder != "" {
			for ending, data := range map[string][]byte{".pdf": pdf, ".svg": svg} {
				if err := os.WriteFile(folder+"/"+name+ending, data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
