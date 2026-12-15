package bdffont

import (
	"image"
	"image/color"
)

type Glyph struct {
	Advance int
	Stride  int
	Rect    image.Rectangle
	Pix     []byte
}

var _ image.Image = (*Glyph)(nil)

func (glyph *Glyph) ColorModel() color.Model {
	return color.AlphaModel
}

func (glyph *Glyph) Bounds() image.Rectangle {
	return glyph.Rect
}

func (glyph *Glyph) At(column, row int) color.Color {
	return glyph.AlphaAt(column, row)
}

func (glyph *Glyph) AlphaAt(column, row int) color.Alpha {
	if !image.Pt(column, row).In(glyph.Rect) {
		return color.Alpha{}
	}

	column -= glyph.Rect.Min.X
	row -= glyph.Rect.Min.Y

	offset := row*glyph.Stride + column/8
	bitmask := byte(0x80 >> (column % 8))

	if glyph.Pix[offset]&bitmask != 0 {
		return color.Alpha{A: 255}
	}

	return color.Alpha{}
}
