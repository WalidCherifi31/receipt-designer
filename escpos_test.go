package main

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func filled(w, h int, c color.Color) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

var (
	black = color.NRGBA{0, 0, 0, 255}
	white = color.NRGBA{255, 255, 255, 255}
)

func TestEncodeRasterSingleRow(t *testing.T) {
	got := EncodeRaster(filled(8, 1, black), false)
	want := []byte{0x1B, 0x40, 0x1D, 0x76, 0x30, 0x00, 0x01, 0x00, 0x01, 0x00, 0xFF, 0x1B, 0x64, 0x04}
	if !bytes.Equal(got, want) {
		t.Fatalf("got % X\nwant % X", got, want)
	}
}

func TestEncodeRasterPadsWidth(t *testing.T) {
	img := filled(9, 1, white)
	img.Set(8, 0, black)
	got := EncodeRaster(img, false)
	want := []byte{0x1B, 0x40, 0x1D, 0x76, 0x30, 0x00, 0x02, 0x00, 0x01, 0x00, 0x00, 0x80, 0x1B, 0x64, 0x04}
	if !bytes.Equal(got, want) {
		t.Fatalf("got % X\nwant % X", got, want)
	}
}

func TestEncodeRasterBands(t *testing.T) {
	got := EncodeRaster(filled(8, 300, white), false)
	h1 := []byte{0x1D, 0x76, 0x30, 0x00, 0x01, 0x00, 0x00, 0x01}
	h2 := []byte{0x1D, 0x76, 0x30, 0x00, 0x01, 0x00, 0x2C, 0x00}
	i1 := bytes.Index(got, h1)
	i2 := bytes.Index(got, h2)
	if i1 != 2 || i2 != 2+8+256 {
		t.Fatalf("band headers at %d and %d, want 2 and %d", i1, i2, 2+8+256)
	}
	if bytes.Count(got, []byte{0x1D, 0x76, 0x30}) != 2 {
		t.Fatalf("want exactly 2 bands")
	}
	if len(got) != 2+8+256+8+44+3 {
		t.Fatalf("len %d, want %d (300 data bytes)", len(got), 2+8+256+8+44+3)
	}
}

func TestEncodeRasterCut(t *testing.T) {
	cut := EncodeRaster(filled(8, 1, white), true)
	if !bytes.HasSuffix(cut, []byte{0x1B, 0x64, 0x04, 0x1D, 0x56, 0x42, 0x00}) {
		t.Fatalf("cut=true suffix % X", cut)
	}
	noCut := EncodeRaster(filled(8, 1, white), false)
	if bytes.Contains(noCut, []byte{0x1D, 0x56}) {
		t.Fatalf("cut=false contains cut command: % X", noCut)
	}
}

func TestEncodeRasterTransparentIsWhite(t *testing.T) {
	got := EncodeRaster(filled(8, 1, color.NRGBA{0, 0, 0, 0}), false)
	if got[10] != 0x00 {
		t.Fatalf("transparent pixel printed: data byte %02X", got[10])
	}
}
