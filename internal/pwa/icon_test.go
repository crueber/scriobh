package pwa

import (
	"bytes"
	"image/color"
	"image/png"
	"testing"
)

func decode(t *testing.T, b []byte) (w int, at func(x, y int) color.NRGBA) {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return img.Bounds().Dx(), func(x, y int) color.NRGBA { return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA) }
}

func TestIconShape(t *testing.T) {
	for _, size := range []int{180, 192, 512} {
		w, at := decode(t, Icon(size, false))
		if w != size {
			t.Fatalf("width %d, want %d", w, size)
		}
		if c := at(0, 0); c.A != 0 {
			t.Errorf("%d: the corner of a rounded icon is not transparent: %v", size, c)
		}
		white := color.NRGBA{0xFF, 0xFF, 0xFF, 0xFF}
		px := func(u float64) int { return int(u * float64(size) / 32) }
		if c := at(size/2, px(4)); c != moss { // above the mark: flat moss
			t.Errorf("%d: background %v, want %v", size, c, moss)
		}
		if c := at(px(12), px(16)); c != white { // the stem line
			t.Errorf("%d: stem %v, want white", size, c)
		}
		for _, y := range []float64{10, 14, 18, 22} { // the four strokes of the Ogham S
			if c := at(px(17), px(y)); c != white {
				t.Errorf("%d: stroke at %v: %v, want white", size, y, c)
			}
		}
		if c := at(px(17), px(16)); c != moss { // between the second and third strokes
			t.Errorf("%d: gap %v, want %v", size, c, moss)
		}
		if c := at(px(9), px(16)); c != moss { // left of the stem: no strokes on that side
			t.Errorf("%d: left of the stem %v, want %v", size, c, moss)
		}
		// Flat: only moss, white, their blend at an edge, and transparency at the corners.
		_, at2 := decode(t, Icon(size, true))
		if c := at2(0, 0); c != moss {
			t.Errorf("%d: a maskable icon is not full bleed: %v", size, c)
		}
	}
}

func TestIconIsDeterministic(t *testing.T) {
	if !bytes.Equal(Icon(192, false), Icon(192, false)) || !bytes.Equal(Icon(192, true), Icon(192, true)) {
		t.Error("the same icon drew twice differently")
	}
	if bytes.Equal(Icon(192, false), Icon(192, true)) {
		t.Error("maskable and any are the same picture")
	}
	if len(Icon(512, false)) > 20<<10 {
		t.Errorf("the 512 icon is %d bytes", len(Icon(512, false)))
	}
}
