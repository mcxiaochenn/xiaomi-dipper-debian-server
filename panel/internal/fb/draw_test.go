package fb

import (
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
)

func TestGoFontSupportsDegreeCelsius(t *testing.T) {
	fonts := map[string][]byte{
		"regular": goregular.TTF,
		"bold":    gobold.TTF,
		"mono":    gomono.TTF,
	}
	for name, data := range fonts {
		f, err := opentype.Parse(data)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, r := range []rune{'°', 'C'} {
			idx, err := f.GlyphIndex(nil, r)
			if err != nil || idx == 0 {
				t.Errorf("%s font missing glyph for %q (U+%04X): idx=%d err=%v", name, r, r, idx, err)
			}
		}
	}
}
