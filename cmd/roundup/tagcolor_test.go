package main

import (
	"math"
	"testing"
)

func TestTagDotColor(t *testing.T) {
	lightness := func(t *testing.T, hex string, dark bool) (l, c float64) {
		t.Helper()
		col, ok := tagDotColor(hex, dark)
		if !ok {
			t.Fatalf("%s did not parse", hex)
		}
		l, c, _ = srgbToOKLCH(float64(col.R)/255, float64(col.G)/255, float64(col.B)/255)
		return l, c
	}

	for _, tc := range []struct {
		name, hex   string
		dark        bool
		wantL       float64
		wantMaxC    float64
		wantAtLeast float64
	}{
		{"a pale colour is darkened for the light theme", "#ceefaa", false, tagLightL, tagLightC, 0.08},
		{"a pale colour keeps its lightness for the dark theme", "#ceefaa", true, tagDarkL, tagDarkC, 0.08},
		{"a dark grey is lightened for the dark theme", "#414042", true, tagDarkL, 0.02, 0},
		{"a dark grey is lightened for the light theme", "#414042", false, tagLightL, 0.02, 0},
		{"a vivid colour is capped in chroma for the light theme", "#2f6bff", false, tagLightL, tagLightC, 0.1},
		{"a vivid colour is capped in chroma for the dark theme", "#2f6bff", true, tagDarkL, tagDarkC, 0.1},
		{"a neutral grey stays grey", "#c0c0c0", false, tagLightL, 0.005, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, c := lightness(t, tc.hex, tc.dark)
			if math.Abs(l-tc.wantL) > 0.02 {
				t.Errorf("lightness: want about %v, got %v", tc.wantL, l)
			}
			if c > tc.wantMaxC+0.01 || c < tc.wantAtLeast {
				t.Errorf("chroma: want between %v and %v, got %v", tc.wantAtLeast, tc.wantMaxC, c)
			}
		})
	}

	t.Run("the hue is kept", func(t *testing.T) {
		_, _, want := srgbToOKLCH(0xce/255.0, 0xef/255.0, 0xaa/255.0)
		col, _ := tagDotColor("#ceefaa", false)
		_, _, got := srgbToOKLCH(float64(col.R)/255, float64(col.G)/255, float64(col.B)/255)
		if math.Abs(want-got) > 0.1 {
			t.Errorf("hue: want about %v, got %v", want, got)
		}
	})

	t.Run("a colour that does not parse gives no dot", func(t *testing.T) {
		for _, hex := range []string{"not a colour", "", "#fff", "ceefaa", "#gggggg", "xceefaa"} {
			if _, ok := tagDotColor(hex, false); ok {
				t.Errorf("%q: want no dot", hex)
			}
		}
	})
}
