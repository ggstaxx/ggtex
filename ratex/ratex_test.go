package ratex

import (
	"context"
	"errors"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ggstaxx/ggtex"
)

// engine is one Engine for the tests, which compiling it once serves.
var engine = New(Options{})

func typeset(t testing.TB, tex string, display bool) *ggtex.Formula {
	t.Helper()
	f, err := engine.Typeset(context.Background(), tex, display)
	if err != nil {
		t.Fatalf("%q: %v", tex, err)
	}
	return f
}

// A formula is laid out in ems about its baseline: one on lines of its own
// stands taller than the same in a line of text.
func TestFormulaIsLaidOutAboutItsBaseline(t *testing.T) {
	const tex = `\sum_{k=1}^{n} \frac{1}{k}`
	inline, display := typeset(t, tex, false), typeset(t, tex, true)
	for _, f := range []*ggtex.Formula{inline, display} {
		if !(f.Width > 1 && f.Height > 0.5 && f.Depth > 0.2 && len(f.Items) >= 6) {
			t.Errorf("laid out %.2f wide, %.2f above and %.2f below in %d items", f.Width, f.Height, f.Depth, len(f.Items))
		}
	}
	if h, H := inline.Height+inline.Depth, display.Height+display.Depth; H < h*1.5 {
		t.Errorf("a formula in a line is %.2f ems tall and one displayed %.2f", h, H)
	}
}

// Every kind of item comes with what its kind names: a glyph its font and
// size, a rule its length, an outline its steps.
func TestItemsHaveWhatTheirKindNames(t *testing.T) {
	seen := map[ggtex.Kind]int{}
	for _, it := range typeset(t, `\frac{a}{b} + \sqrt{x} + \overbrace{y+z} + \boxed{w} + \colorbox{red}{c}`, true).Items {
		seen[it.Kind]++
		switch it.Kind {
		case ggtex.Glyph:
			if it.Char == 0 || it.Font == "" || it.Size <= 0 {
				t.Errorf("a glyph is %q in %q at %v", it.Char, it.Font, it.Size)
			}
		case ggtex.Line:
			if it.Width <= 0 || it.Thickness <= 0 {
				t.Errorf("a rule is %v long and %v thick", it.Width, it.Thickness)
			}
		case ggtex.Rect:
			if it.Width <= 0 || it.Height <= 0 {
				t.Errorf("a box is %v by %v", it.Width, it.Height)
			}
		case ggtex.Path:
			if len(it.Path) < 2 || it.Path[0].Op != ggtex.MoveTo {
				t.Errorf("an outline is %v", it.Path)
			}
		default:
			t.Errorf("an item is of kind %d", it.Kind)
		}
	}
	for _, k := range []ggtex.Kind{ggtex.Glyph, ggtex.Line, ggtex.Rect, ggtex.Path} {
		if seen[k] == 0 {
			t.Errorf("no item of kind %d: %v", k, seen)
		}
	}
}

// What the TeX gives no color is the ink's, to be drawn as the text
// around the formula is; what it colors is its own.
func TestOnlyWhatTheTeXColorsHasAColor(t *testing.T) {
	var red, inked int
	for _, it := range typeset(t, `\textcolor{red}{x} + \frac{a}{b} + \sqrt{y}`, true).Items {
		switch {
		case it.Color.Ink:
			inked++
		case it.Color.NRGBA == color.NRGBA{0xff, 0, 0, 0xff}:
			red++
		default:
			t.Errorf("an item is %v, neither the ink nor red", it.Color)
		}
	}
	if red != 1 || inked < 6 {
		t.Errorf("%d items are red and %d the ink's, want one and the rest", red, inked)
	}
}

// What is not TeX is refused with what is wrong with it; the next formula
// is laid out all the same.
func TestBadFormulasAreRefused(t *testing.T) {
	for _, tex := range []string{
		`\frac{a}{`,
		`\notacommand{x}`,
		`\begin{matrix} a`,
		`\def\a{\a\a}\a`,
		`\left(`,
		`a^b^c`,
		strings.Repeat("x", MaxSource+1),
	} {
		_, err := engine.Typeset(context.Background(), tex, true)
		if se, ok := errors.AsType[*ggtex.SyntaxError](err); !ok || se.Message == "" {
			t.Errorf("%.20q: %v, want a syntax error", tex, err)
		}
	}
	typeset(t, `x`, false)
}

// A formula not laid out in time is stopped where it is and refused, and
// the engine lays the next one out; a caller that gives up has its own
// context's error.
func TestAFormulaThatTakesTooLongIsStopped(t *testing.T) {
	// Long enough that a microsecond does not see it through.
	slow := strings.Repeat(`\frac{\sqrt{a}}{\sqrt[3]{b}}`, 400)
	hasty := New(Options{Timeout: time.Microsecond})
	defer hasty.Close()
	if err := hasty.Warm(); err != nil {
		t.Fatal(err)
	}
	_, err := hasty.Typeset(context.Background(), slow, true)
	if _, ok := errors.AsType[*ggtex.SyntaxError](err); !ok {
		t.Errorf("out of time: %v, want a syntax error", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := engine.Typeset(ctx, `x`, false); !errors.Is(err, context.Canceled) {
		t.Errorf("given up: %v, want the context's error", err)
	}
	typeset(t, `x`, false)
}

// An engine closed lays nothing out, whether or not it ever did.
func TestAClosedEngineRefuses(t *testing.T) {
	for _, used := range []bool{false, true} {
		e := New(Options{CacheDir: t.TempDir()})
		if used {
			if _, err := e.Typeset(context.Background(), `x`, false); err != nil {
				t.Fatal(err)
			}
		}
		if err := e.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
		if _, err := e.Typeset(context.Background(), `x`, false); err == nil {
			t.Errorf("a closed engine laid a formula out")
		}
	}
}

// A cache directory that cannot be used is done without: one that cannot
// be made, and one whose files are not what was kept there.
func TestAnUnusableCacheDirIsDoneWithout(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	spoiled := t.TempDir()
	kept := New(Options{CacheDir: spoiled})
	if err := kept.Warm(); err != nil {
		t.Fatal(err)
	}
	kept.Close()
	var files int
	err := filepath.WalkDir(spoiled, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		files++
		return os.WriteFile(path, []byte("not what was kept"), 0o644)
	})
	if err != nil || files == 0 {
		t.Fatalf("%d files were kept: %v", files, err)
	}
	for name, dir := range map[string]string{"under a file": filepath.Join(file, "cache"), "spoiled": spoiled} {
		e := New(Options{CacheDir: dir})
		if _, err := e.Typeset(context.Background(), `x`, false); err != nil {
			t.Errorf("a cache directory %s: %v", name, err)
		}
		e.Close()
	}
}

// Whatever is written, RaTeX answers: a formula, or what is wrong with it.
func FuzzTypeset(f *testing.F) {
	for _, s := range []string{`x`, `\frac{a}{b}`, `\begin{aligned}a&=b\\c&=d\end{aligned}`, `\left(\frac12\right)`, `\sqrt[3]{x}`, `\text{가} \ce{H2O}`, `{`, `\\`, `^`, `\def\a{\a}\a`} {
		f.Add(s, true)
	}
	f.Fuzz(func(t *testing.T, tex string, display bool) {
		if _, err := engine.Typeset(context.Background(), tex, display); err != nil {
			if _, ok := errors.AsType[*ggtex.SyntaxError](err); !ok {
				t.Fatalf("%q: %v", tex, err)
			}
		}
	})
}

var benchFormulas = []string{
	`x^2`,
	`\sum_{k=1}^{n} \frac{1}{k}`,
	`\int_{-\infty}^{\infty} e^{-x^2}\,dx = \sqrt{\pi}`,
	`\begin{aligned} \nabla \cdot \mathbf{E} &= \frac{\rho}{\varepsilon_0} \\ \nabla \times \mathbf{B} &= \mu_0 \mathbf{J} + \mu_0 \varepsilon_0 \frac{\partial \mathbf{E}}{\partial t} \end{aligned}`,
	`\begin{pmatrix} a_{11} & \cdots & a_{1n} \\ \vdots & \ddots & \vdots \\ a_{m1} & \cdots & a_{mn} \end{pmatrix}`,
}

func BenchmarkTypeset(b *testing.B) {
	typeset(b, `x`, false)
	i := 0
	for b.Loop() {
		typeset(b, benchFormulas[i%len(benchFormulas)], true)
		i++
	}
}

func BenchmarkCompile(b *testing.B) {
	for b.Loop() {
		e := New(Options{})
		if err := e.Warm(); err != nil {
			b.Fatal(err)
		}
		e.Close()
	}
}

func BenchmarkCompileCached(b *testing.B) {
	dir := b.TempDir()
	New(Options{CacheDir: dir}).Warm()
	for b.Loop() {
		e := New(Options{CacheDir: dir})
		if err := e.Warm(); err != nil {
			b.Fatal(err)
		}
		e.Close()
	}
}
