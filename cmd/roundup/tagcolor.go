package main

import (
	"math"
	"strconv"

	"github.com/egoist/mygo/ui"
)

const (
	tagLightL, tagLightC = 0.66, 0.17
	tagDarkL, tagDarkC   = 0.74, 0.15
)

// tagDotColor sets a #rrggbb colour to the theme's lightness and chroma, keeping its hue.
func tagDotColor(hex string, dark bool) (col ui.Color, ok bool) {
	r, g, b, ok := parseHexRGB(hex)
	if !ok {
		return ui.Color{}, false
	}
	l, c, h := srgbToOKLCH(r, g, b)
	if dark {
		l, c = tagDarkL, min(c, tagDarkC)
	} else {
		l, c = tagLightL, min(c, tagLightC)
	}
	r, g, b = oklchToSRGB(l, c, h)
	return ui.RGBA(channelByte(r), channelByte(g), channelByte(b), 1), true
}

func parseHexRGB(s string) (r, g, b float64, ok bool) {
	if len(s) != 7 || s[0] != '#' {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(s[1:], 16, 24)
	if err != nil {
		return 0, 0, 0, false
	}
	return float64(v>>16&0xff) / 255, float64(v>>8&0xff) / 255, float64(v&0xff) / 255, true
}

func channelByte(v float64) uint8 {
	return uint8(math.Round(min(max(v, 0), 1) * 255))
}

func srgbToLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func linearToSRGB(v float64) float64 {
	if v <= 0.0031308 {
		return 12.92 * v
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}

// The matrices are from Björn Ottosson's OKLab reference, https://bottosson.github.io/posts/oklab/.
func srgbToOKLCH(r, g, b float64) (l, c, h float64) {
	r, g, b = srgbToLinear(r), srgbToLinear(g), srgbToLinear(b)
	lc := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	mc := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	sc := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	l = 0.2104542553*lc + 0.7936177850*mc - 0.0040720468*sc
	a := 1.9779984951*lc - 2.4285922050*mc + 0.4505937099*sc
	bb := 0.0259040371*lc + 0.7827717662*mc - 0.8086757660*sc
	return l, math.Hypot(a, bb), math.Atan2(bb, a)
}

func oklchToSRGB(l, c, h float64) (r, g, b float64) {
	a, bb := c*math.Cos(h), c*math.Sin(h)
	lc := math.Pow(l+0.3963377774*a+0.2158037573*bb, 3)
	mc := math.Pow(l-0.1055613458*a-0.0638541728*bb, 3)
	sc := math.Pow(l-0.0894841775*a-1.2914855480*bb, 3)
	r = 4.0767416621*lc - 3.3077115913*mc + 0.2309699292*sc
	g = -1.2684380046*lc + 2.6097574011*mc - 0.3413193965*sc
	b = -0.0041960863*lc - 0.7034186147*mc + 1.7076147010*sc
	return linearToSRGB(min(max(r, 0), 1)), linearToSRGB(min(max(g, 0), 1)), linearToSRGB(min(max(b, 0), 1))
}
