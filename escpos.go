package main

import (
	"image"
	"image/color"
)

// maxBandRows is the number of dot rows sent per GS v 0 command. Many printers
// have small receive buffers, so long receipts are split into bands.
const maxBandRows = 256

// EncodeRaster converts img into an ESC/POS byte stream: initialise, the image as
// GS v 0 raster bands (1 = black dot, MSB = leftmost), a short feed and, if cut
// is true, a partial cut.
func EncodeRaster(img image.Image, cut bool) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	rowBytes := (w + 7) / 8

	out := make([]byte, 0, 2+h*rowBytes+(h/maxBandRows+1)*8+7)
	out = append(out, 0x1B, 0x40) // ESC @: initialise

	for y0 := 0; y0 < h; y0 += maxBandRows {
		rows := min(maxBandRows, h-y0)
		out = append(out, 0x1D, 0x76, 0x30, 0x00,
			byte(rowBytes), byte(rowBytes>>8), byte(rows), byte(rows>>8))
		for y := y0; y < y0+rows; y++ {
			for xb := 0; xb < rowBytes; xb++ {
				var v byte
				for bit := 0; bit < 8; bit++ {
					x := xb*8 + bit
					if x < w && isBlack(img.At(b.Min.X+x, b.Min.Y+y)) {
						v |= 0x80 >> bit
					}
				}
				out = append(out, v)
			}
		}
	}

	out = append(out, 0x1B, 0x64, 0x04) // ESC d 4: feed 4 lines
	if cut {
		out = append(out, 0x1D, 0x56, 0x42, 0x00) // GS V 66 0: partial cut
	}
	return out
}

// isBlack reports whether a pixel should be printed: mostly opaque and darker
// than mid-grey.
func isBlack(c color.Color) bool {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	if n.A < 128 {
		return false
	}
	lum := (299*int(n.R) + 587*int(n.G) + 114*int(n.B)) / 1000
	return lum < 128
}
