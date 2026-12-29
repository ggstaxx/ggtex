// Command viewer typesets the TeX typed into it, as it is typed.
//
//	go run ./examples/viewer
//	go run ./examples/viewer '\int_0^1 x^2\,dx = \frac{1}{3}'
//
// It shows what an application does with ggtex: one ratex.Engine, a
// texview.Cache that lays formulas out off the window's goroutine, and a
// texview.View for each formula laid out.
package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/ggstaxx/ggtex/ratex"
	"github.com/ggstaxx/ggtex/texview"
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"
)

const hello = `\sum_{k=1}^{n} \frac{1}{k^2} \le \int_{-\infty}^{\infty} e^{-x^2}\,dx = \sqrt{\pi}`

func main() {
	first := hello
	if len(os.Args) > 1 {
		first = strings.Join(os.Args[1:], " ")
	}
	// The compiled engine is kept, so that only the first run compiles it.
	var o ratex.Options
	if dir, err := os.UserCacheDir(); err == nil {
		o.CacheDir = filepath.Join(dir, "ggtex-viewer")
	}
	engine := ratex.New(o)
	defer engine.Close()
	go engine.Warm()

	err := ggui.NewApp(ggui.AppConfig{
		ID:     "dev.ggtex.viewer",
		Title:  "ggtex",
		Width:  720,
		Height: 360,
	}, func(b ggui.Build) ggui.Widget {
		cache := texview.NewCache(engine, b.Port().Post, 256)
		tex := ggui.State(first)
		formula := ggui.View(tex, func(tex string) ggui.Widget {
			if strings.TrimSpace(tex) == "" {
				return ggui.Empty()
			}
			return ggui.View(cache.Get(tex, true), func(r texview.Result) ggui.Widget {
				switch {
				case r.Formula != nil:
					return texview.View(r.Formula, texview.Options{Size: 28, Ink: theme.Fg, Label: tex})
				case r.Err != nil:
					return widget.Text(r.Err.Error()).Color(theme.Destructive)
				}
				return ggui.Empty()
			})
		})
		return widget.Column(
			widget.Box(ui.TextField(tex).Placeholder("TeX")).Pad(10),
			ui.Divider(),
			widget.Expanded(widget.Center(formula)),
		).Stretch()
	}).Run()
	if err != nil {
		log.Fatal(err)
	}
}
