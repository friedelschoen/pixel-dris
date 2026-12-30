package bdffont

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"image"
	"io"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

type Face struct {
	Spacing int

	glyphs  map[rune]*Glyph
	ascent  int
	descent int
}

var _ font.Face = (*Face)(nil)

func Decode(reader io.Reader) (*Face, error) {
	face := &Face{
		Spacing: 1,
		glyphs:  make(map[rune]*Glyph),
	}

	scanner := bufio.NewScanner(reader)

	var glyph *Glyph
	encoding := -1
	readingBitmap := false
	hasBounds := false
	bitmapRows := 0

	for scanner.Scan() {
		eline := strings.TrimSpace(scanner.Text())
		option, params, _ := strings.Cut(eline, " ")

		switch option {
		case "FONT_ASCENT":
			if _, err := fmt.Sscanf(params, "%d", &face.ascent); err != nil {
				return nil, err
			}

		case "FONT_DESCENT":
			if _, err := fmt.Sscanf(params, "%d", &face.descent); err != nil {
				return nil, err
			}

		case "STARTCHAR":
			glyph = &Glyph{}
			encoding = -1
			readingBitmap = false
			hasBounds = false
			bitmapRows = 0

		case "ENDCHAR":
			if glyph != nil {
				if !hasBounds ||
					!readingBitmap ||
					bitmapRows != glyph.Rect.Dy() ||
					len(glyph.Pix) != glyph.Stride*glyph.Rect.Dy() {
					return nil, fmt.Errorf(
						"invalid glyph %d", encoding,
					)
				}

				if encoding >= 0 {
					face.glyphs[rune(encoding)] = glyph
				}
			}

			glyph = nil
			readingBitmap = false

		case "ENCODING":
			if glyph != nil {
				if _, err := fmt.Sscanf(params, "%d", &encoding); err != nil {
					return nil, err
				}
			}

		case "DWIDTH":
			if glyph != nil {
				if _, err := fmt.Sscanf(params, "%d", &glyph.Advance); err != nil {
					return nil, err
				}
			}

		case "BBX":
			if glyph == nil {
				continue
			}

			var width, height, offsetX, offsetY int
			if _, err := fmt.Sscanf(params, "%d %d %d %d", &width, &height, &offsetX, &offsetY); err != nil {
				return nil, err
			}

			if width < 0 || height < 0 || width > 4096 || height > 4096 {
				return nil, fmt.Errorf(
					"invalid glyph dimensions: %dx%d",
					width, height,
				)
			}

			glyph.Rect = image.Rect(
				offsetX,
				-offsetY-height,
				offsetX+width,
				-offsetY,
			)

			glyph.Stride = (width + 7) / 8
			glyph.Pix = make(
				[]byte, 0, glyph.Stride*height,
			)

			hasBounds = true

		case "BITMAP":
			if glyph == nil || !hasBounds {
				return nil, fmt.Errorf("unexpected BITMAP")
			}

			readingBitmap = true

		default:
			if glyph == nil || !readingBitmap {
				continue
			}

			bitmapRow, err := hex.DecodeString(eline)
			if err != nil {
				return nil, err
			}

			if len(bitmapRow) != glyph.Stride {
				return nil, fmt.Errorf(
					"invalid bitmap row for glyph %d: expected %d bytes, got %d",
					encoding,
					glyph.Stride,
					len(bitmapRow),
				)
			}

			if bitmapRows >= glyph.Rect.Dy() {
				return nil, fmt.Errorf(
					"too many bitmap rows for glyph %d",
					encoding,
				)
			}

			glyph.Pix = append(glyph.Pix, bitmapRow...)
			bitmapRows++
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	if glyph != nil {
		return nil, fmt.Errorf("unterminated glyph")
	}

	if len(face.glyphs) == 0 {
		return nil, fmt.Errorf("no BDF glyphs")
	}

	return face, nil
}

func (face *Face) Close() error {
	// nothing to close
	return nil
}

func (face *Face) Glyph(dot fixed.Point26_6, chr rune) (
	destination image.Rectangle,
	mask image.Image,
	maskPoint image.Point,
	advance fixed.Int26_6,
	ok bool,
) {
	glyph, ok := face.glyphs[chr]
	if !ok {
		return
	}

	origin := image.Pt(dot.X.Round(), dot.Y.Round())

	destination = glyph.Bounds().Add(origin)
	mask = glyph
	maskPoint = glyph.Bounds().Min
	advance = fixed.I(glyph.Advance)
	return
}

func (face *Face) GlyphBounds(chr rune) (
	bounds fixed.Rectangle26_6,
	advance fixed.Int26_6,
	ok bool,
) {
	glyph, ok := face.glyphs[chr]
	if !ok {
		return
	}

	rectangle := glyph.Bounds()
	bounds = fixed.R(
		rectangle.Min.X,
		rectangle.Min.Y,
		rectangle.Max.X,
		rectangle.Max.Y,
	)
	advance = fixed.I(glyph.Advance)
	return
}

func (face *Face) GlyphAdvance(chr rune) (advance fixed.Int26_6, ok bool) {
	glyph, ok := face.glyphs[chr]
	if !ok {
		return
	}

	return fixed.I(glyph.Advance), true
}

func (face *Face) Kern(r0, r1 rune) fixed.Int26_6 {
	return fixed.I(face.Spacing)
}

func (face *Face) Metrics() font.Metrics {
	return font.Metrics{
		Height:     fixed.I(face.ascent + face.descent),
		Ascent:     fixed.I(face.ascent),
		Descent:    fixed.I(face.descent),
		CaretSlope: image.Pt(0, 1),
	}
}
