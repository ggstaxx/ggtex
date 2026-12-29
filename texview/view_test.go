package texview

import (
	"context"
	"image/color"
	"math"
	"testing"

	"github.com/ggstaxx/ggtex"
	"github.com/ggstaxx/ggtex/ratex"
	"github.com/ironpark/ggui"
)

var engine = ratex.New(ratex.Options{})

func typeset(t *testing.T, tex string) *ggtex.Formula {
	t.Helper()
	f, err := engine.Typeset(context.Background(), tex, true)
	if err != nil {
		t.Fatalf("%q: %v", tex, err)
	}
	return f
}

func near(a, b float64) bool { return math.Abs(a-b) <= 0.01 }

// A formula's view is as large as the formula at its size, on the
// formula's baseline, and grows with the text scale as the text around it
// does.
func TestViewIsAsLargeAsTheFormula(t *testing.T) {
	const size = 20
	f := typeset(t, `\sum_{k=1}^{n} \frac{1}{k} + \sqrt{y}`)
	for _, scale := range []float64{1, 1.5} {
		v := View(f, Options{Size: size, Ink: color.White, Label: "a sum"})
		p := ggui.NewProbe(ggui.Provide(ggui.TextScaleKey, scale, v), ggui.Sz(1600, 400)).Loose()
		got := p.Frame()
		em := size * scale
		if !near(got.W, f.Width*em) || !near(got.H, (f.Height+f.Depth)*em) {
			t.Errorf("at a text scale of %v the view is %v, the formula %.2f by %.2f", scale, got, f.Width*em, (f.Height+f.Depth)*em)
		}
		if b, ok := ggui.BaselineOf(v); !ok || !near(b, f.Height*em) {
			t.Errorf("at a text scale of %v the view's baseline is %.2f (%v), the formula's %.2f", scale, b, ok, f.Height*em)
		}
		p.Close()
	}
}

// Every glyph RaTeX asks for is in a font there is: KaTeX's, or, for what
// KaTeX's lack, the interface's.
func TestGlyphsAreInKaTeXFonts(t *testing.T) {
	f := typeset(t, `x + \mathbb{R} \mathcal{L} \mathfrak{g} \mathsf{s} \mathtt{t} \mathscr{S} \mathbf{b} \boldsymbol{\alpha} \textit{i} \sum \int \Bigg( \sqrt{y} \text{가}`)
	used := map[string]bool{}
	var foreign int
	for _, it := range f.Items {
		if it.Kind != ggtex.Glyph {
			continue
		}
		used[it.Font] = true
		switch {
		case font(it.Font) != nil:
		case it.Char >= 0x2e80:
			foreign++
		default:
			t.Errorf("%q (U+%04X) is in %q, which is no font of KaTeX's", it.Char, it.Char, it.Font)
		}
	}
	if len(used) < 10 || foreign != 1 {
		t.Errorf("the formula is in %d fonts, %d glyphs in none of KaTeX's: %v", len(used), foreign, used)
	}
}
