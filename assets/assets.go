// Package assets embeds the resource files used by the live display tests:
// 320x320 JPEG backgrounds and the .th animation theme.
package assets

import _ "embed"

// JPEG backgrounds (320x320) shown on the display's background layer.
var (
	//go:embed backgrounds/black.jpg
	Black []byte

	//go:embed backgrounds/checker8.jpg
	Checker8 []byte

	//go:embed backgrounds/colorbars.jpg
	Colorbars []byte

	//go:embed backgrounds/gradient_h_red_blue.jpg
	GradientHRedBlue []byte

	//go:embed backgrounds/gray_steps.jpg
	GraySteps []byte
)

// CatTheme is the embedded .th animation theme (90 frames, 15 fps).
//
//go:embed themes/cat.th
var CatTheme []byte
