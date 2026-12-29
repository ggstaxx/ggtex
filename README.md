<div align="center">

# GGTeX

TeX mathematics for [GGUI](https://github.com/ironpark/ggui).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/formulas-dark.png">
  <img src="docs/formulas-light.png" width="860" alt="Four formulas drawn by ggtex, each above the TeX it was typeset from: a Gaussian integral, Euler's product for the zeta function, the Schrodinger equation, and Cauchy's integral formula beside a determinant.">
</picture>

</div>

Typeset formulas as KaTeX does and draw them on the canvas. No cgo, no WebView and no library to install.

## Quickstart

```go
engine := ratex.New(ratex.Options{})
defer engine.Close()

formula, err := engine.Typeset(context.Background(), `\int_0^1 x^2\,dx = \frac{1}{3}`, true)
if err != nil {
	log.Fatal(err)
}
ggui.NewApp(ggui.AppConfig{Title: "Hello", Width: 400, Height: 200},
	func(ggui.Build) ggui.Widget {
		return widget.Center(texview.View(formula, texview.Options{Size: 24}))
	}).Run()
```

## Packages

| Package | Description |
| --- | --- |
| `ggtex` | `Typesetter`, the interface a backend implements, and `Formula`, what it lays out: glyphs, rules and outlines in ems about a baseline. It imports neither ggui nor an engine. |
| `ggtex/ratex` | The backend: [RaTeX](https://github.com/erweixin/RaTeX), a port of KaTeX to Rust, compiled to WebAssembly and run by wazero. |
| `ggtex/texview` | The ggui widget that draws a `Formula`, and a `Cache` that lays formulas out off the UI goroutine. |

`examples/viewer` puts them together: the TeX typed into it, typeset as
it is typed.

```sh
go run ./examples/viewer
go run ./examples/viewer '\begin{pmatrix} a & b \\ c & d \end{pmatrix}'
```

## Drawing a formula

`texview.View` is a widget as large as the formula, with the formula's
baseline, so a line of text sets it among its words:

```go
widget.RichText(
	widget.Span("The area "),
	widget.WidgetSpan(texview.View(formula, texview.Options{Size: 14, Label: tex})).Alt("$"+tex+"$"),
	widget.Span(" of it."),
)
```

Glyphs are drawn as text in KaTeX's fonts, which the package embeds, and
rules and outlines as shapes. Nothing is made a picture of, so a formula
is sharp at any scale and grows with the text scale as the text around it
does. What the TeX gives no color is drawn in `Options.Ink`, which may be
a theme's color; `Options.Label` is what a screen reader says for it.

A `Formula` holds no size or color, so one laid out is drawn at any.
The last argument of `Typeset` chooses between a formula on lines of its
own (`$$...$$`) and one in a line of text (`$...$`), which is set smaller
and tighter.

### Many formulas

Laying a formula out is quick but not free, and a page is built again
and again. A `texview.Cache` lays each formula out once, on a goroutine
of its own, and keeps it:

```go
cache := texview.NewCache(engine, b.Port().Post, 1024)

ggui.View(cache.Get(tex, false), func(r texview.Result) ggui.Widget {
	switch {
	case r.Formula != nil:
		return texview.View(r.Formula, texview.Options{Size: 14})
	case r.Err != nil:
		return widget.Text(r.Err.Error())
	}
	return widget.Text(tex) // still being laid out
})
```

## The engine

Make one `ratex.Engine` for the application. It lays one formula out at
a time, from any goroutine.

| | |
| --- | --- |
| A formula | 0.56 ms |
| The first formula, which compiles the module | 1.0 s |
| The same with `Options.CacheDir`, after a machine's first start | 52 ms |

The times are means over five formulas, from `x^2` to a matrix, on one
core of a busy Neoverse-N1 server. `Engine.Warm` compiles ahead, on a
goroutine of the application's, so that the first formula does not wait.

What is not TeX, or TeX that RaTeX does not know, is a
`*ggtex.SyntaxError` with what is wrong with it. The module runs in a
sandbox with no files, clock or network and 256 MiB of memory at most,
and is stopped when a formula takes longer than `Options.Timeout` (3 s
unless set), so TeX from others is safe to typeset. Looking out for that
is half of a formula's time.

`ratex/build/build.sh` builds the embedded module from the crate beside
it, which pins RaTeX's revision.

## What it does not do

- What RaTeX does not cover is a syntax error: `multline`, `\label` and
  `\eqref`, `\DeclareMathOperator` among others.
- Only mathematics is typeset: finding `$...$` in a document is the
  application's.
- A formula is not broken across lines.

## Development

```sh
go test ./...
go test ./ratex -fuzz FuzzTypeset
go test ./ratex -bench .
```

`nix develop` has Go; `nix develop .#build` has the Rust that builds the
module.

## License

MIT. RaTeX is under the MIT license (`ratex/LICENSE-RaTeX`), and KaTeX's
fonts under the SIL Open Font License (`texview/fonts`).
