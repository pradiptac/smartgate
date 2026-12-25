package paper

import (
	"strings"
	"testing"
)

func TestScripts(t *testing.T) {
	t.Parallel()
	for script, name := range map[string]string{
		"Latin": "Zoë Nair", "Devanagari": "क्षितिज त्रिपाठी", "Bengali": "শ্রীমতী বন্দ্যোপাধ্যায়", "Gujarati": "કૃષ્ણકાન્ત", "Gurmukhi": "ਗੁਰਪ੍ਰੀਤ ਸਿੰਘ",
		"Kannada": "ಕೃಷ್ಣಮೂರ್ತಿ", "Malayalam": "ലക്ഷ്മി", "Oriya": "ଲକ୍ଷ୍ମୀ", "Tamil": "லக்ஷ்மி", "Telugu": "శ్రీనివాస్", "Arabic": "عائشة", "Greek": "Ελένη",
	} {
		lines := newTypesetter().lines(name, 5, true, 200, 1)
		if len(lines) != 1 || lines[0].Width <= 0 || len(lines[0].outline(0, 0)) == 0 {
			t.Errorf("%s: %d lines", script, len(lines))
			continue
		}
		for _, run := range lines[0].runs {
			for _, g := range run.Glyphs {
				if g.GlyphID == 0 {
					t.Errorf("%s: a character of %q has no shape", script, name)
				}
			}
		}
	}
}

func TestLongTextIsCut(t *testing.T) {
	t.Parallel()
	for _, limit := range []int{1, 2} {
		lines := newTypesetter().lines(strings.Repeat("Venkatanarasimharajuvaripeta ", 9), 5, true, 46, limit)
		if len(lines) != limit {
			t.Errorf("%d lines, want %d", len(lines), limit)
		}
		for _, l := range lines {
			if l.Width > 46 {
				t.Errorf("a line of %.1f mm does not fit", l.Width)
			}
		}
	}
	if lines := newTypesetter().lines("", 5, true, 46, 1); len(lines) != 0 {
		t.Errorf("no text has %d lines", len(lines))
	}
}
