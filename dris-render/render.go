package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"log/slog"
	"math"
	"strconv"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

const (
	PageSeconds    = 6
	ScrollSpeed    = 20.0 // Pixels per second.
	ScrollGap      = 16
	displayWidth   = 64
	displayHeight  = 16
	textHeight     = displayHeight/2 - 1
	alphaThreshold = 0x90
)

var (
	black    = color.RGBA{0, 0, 0, 255}
	white    = color.RGBA{255, 255, 255, 255}
	amber    = color.RGBA{255, 181, 46, 255}
	red      = color.RGBA{255, 68, 68, 255}
	gray     = color.RGBA{102, 102, 102, 255}
	pageGray = color.RGBA{85, 85, 85, 255}
)

type Page struct {
	Departures   []Departure
	Now          time.Time
	Stale, Ready bool
	Index, Count int
}

func gcd(first, second int) int {
	for second != 0 {
		first, second = second, first%second
	}
	return first
}

func lcm(first, second int) int {
	return first / gcd(first, second) * second
}

func labels(departure Departure, now time.Time) (string, string) {
	if departure.Expected.Sub(now) < time.Minute {
		return "NU", ""
	}
	plannedMinutes := max(0, int(math.Ceil(departure.Planned.Sub(now).Minutes())))
	delay := max(0, int(math.Ceil(departure.Expected.Sub(departure.Planned).Minutes())))
	delayLabel := ""
	if delay > 0 {
		delayLabel = fmt.Sprintf("+%d", delay)
	}
	return strconv.Itoa(plannedMinutes), delayLabel
}

func palette(page Page) color.Palette {
	colors := color.Palette{black, white, amber, red, gray, pageGray}
	for _, departure := range page.Departures {
		for _, ink := range []color.RGBA{departure.FG, departure.BG} {
			if colors[colors.Index(ink)] != ink {
				colors = append(colors, ink)
			}
		}
	}
	return colors
}

func textMask(face font.Face, text string) *image.Alpha {
	if text == "" {
		return image.NewAlpha(image.Rect(0, 0, 0, textHeight))
	}

	bounds, advance := font.BoundString(face, text)
	left := min(0, bounds.Min.X.Floor())
	right := max(advance.Ceil(), bounds.Max.X.Ceil())

	maskWidth := max(0, right-left)
	mask := image.NewAlpha(image.Rect(0, 0, maskWidth, textHeight))

	baseline := textHeight - face.Metrics().Descent.Ceil()

	drawer := font.Drawer{
		Dst:  mask,
		Src:  image.NewUniform(color.Alpha{A: 0xff}),
		Face: face,
		Dot:  fixed.P(-left, baseline),
	}
	drawer.DrawString(text)

	for index, opacity := range mask.Pix {
		if opacity >= alphaThreshold {
			mask.Pix[index] = 0xff
		} else {
			mask.Pix[index] = 0x00
		}
	}

	return mask
}

func paint(frame draw.Image, mask *image.Alpha, viewport image.Rectangle, ink color.Color) {
	destination := viewport.Intersect(mask.Bounds().Add(viewport.Min))
	draw.DrawMask(frame, destination, image.NewUniform(ink), image.Point{}, mask, mask.Bounds().Min, draw.Over)
}

type Marquee struct {
	Image    *image.Paletted
	Viewport image.Rectangle
	Period   int
}

type PreparedPage struct {
	Background *image.Paletted
	Marquees   []Marquee
}

func preparePage(face font.Face, page Page) *PreparedPage {
	background := image.NewPaletted(image.Rect(0, 0, displayWidth, displayHeight), palette(page))
	prepared := &PreparedPage{Background: background}
	if len(page.Departures) == 0 {
		label := "GEEN RITTEN"
		if page.Stale || !page.Ready {
			label = "GEEN DATA"
		}
		paint(background, textMask(face, label), image.Rect(0, 0, displayWidth, textHeight), amber)
	}
	for index, departure := range page.Departures {
		if index >= 2 {
			break
		}
		row := index * 8
		lineMask := textMask(face, departure.Line)
		lineWidth := min(19, max(13, lineMask.Bounds().Dx()+2))
		draw.Draw(background, image.Rect(0, row, lineWidth, row+textHeight), image.NewUniform(departure.BG), image.Point{}, draw.Src)
		lineStart := max(0, (lineWidth-lineMask.Bounds().Dx())/2)
		paint(background, lineMask, image.Rect(lineStart, row, lineWidth, row+textHeight), departure.FG)
		mainLabel, delayLabel := labels(departure, page.Now)
		mainMask := textMask(face, mainLabel)
		delayMask := textMask(face, delayLabel)
		timeStart := max(lineWidth+2, displayWidth-mainMask.Bounds().Dx()-delayMask.Bounds().Dx())
		paint(background, mainMask, image.Rect(timeStart, row, displayWidth, row+textHeight), amber)
		delayStart := timeStart + mainMask.Bounds().Dx()
		if delayLabel != "" && delayStart < displayWidth {
			paint(background, delayMask, image.Rect(delayStart, row, displayWidth, row+textHeight), red)
		}
		viewport := image.Rect(lineWidth+1, row, timeStart-1, row+textHeight)
		if !viewport.Empty() {
			destinationMask := textMask(face, departure.Destination)
			if destinationMask.Bounds().Dx() <= viewport.Dx() || ScrollSpeed <= 0 {
				paint(background, destinationMask, viewport, white)
			} else {
				period := destinationMask.Bounds().Dx() + ScrollGap
				strip := image.NewPaletted(image.Rect(0, 0, period+viewport.Dx(), textHeight), background.Palette)
				paint(strip, destinationMask, image.Rect(0, 0, period, textHeight), white)
				// Copy the already rasterized first cycle, including black spacing.
				draw.Draw(strip, image.Rect(period, 0, period+viewport.Dx(), textHeight), strip, image.Point{}, draw.Src)
				prepared.Marquees = append(prepared.Marquees, Marquee{Image: strip, Viewport: viewport, Period: period})
			}
		}
		if page.Stale {
			background.Set(63, row+7, red)
		} else if !departure.Realtime {
			background.Set(63, row+7, gray)
		}
	}
	if page.Count > 1 {
		start := displayWidth * page.Index / page.Count
		end := min(63, displayWidth*(page.Index+1)/page.Count)
		if start < end {
			draw.Draw(background, image.Rect(start, 15, end, 16), image.NewUniform(pageGray), image.Point{}, draw.Src)
		}
	}
	return prepared
}

func (prepared *PreparedPage) Render(scrollPixels int) *image.Paletted {
	frame := image.NewPaletted(prepared.Background.Bounds(), prepared.Background.Palette)
	copy(frame.Pix, prepared.Background.Pix)
	for _, marquee := range prepared.Marquees {
		offset := scrollPixels % marquee.Period
		draw.Draw(frame, marquee.Viewport, marquee.Image, image.Pt(offset, 0), draw.Src)
	}
	return frame
}

func renderAnimation(face font.Face, page Page) *gif.GIF {
	prepared := preparePage(face, page)
	animation := &gif.GIF{LoopCount: 0, Config: image.Config{ColorModel: prepared.Background.Palette, Width: displayWidth, Height: displayHeight}}

	if len(prepared.Marquees) == 0 {
		// no scrolling, make a static GIF
		animation.Image = append(animation.Image, prepared.Background)
		animation.Delay = append(animation.Delay, 0)
		animation.Disposal = append(animation.Disposal, gif.DisposalNone)
		animation.LoopCount = -1
		return animation
	}

	cyclePixels := 1
	for _, marquee := range prepared.Marquees {
		cyclePixels = lcm(cyclePixels, marquee.Period)
	}

	cycleTicks := 100 * cyclePixels / ScrollSpeed
	totalTicks := min(cycleTicks, 2*100*PageSeconds)

	slog.Debug("animation specs:", "ticks", totalTicks, "cycleticks", cycleTicks)

	// Frame boundaries follow pixel transitions, not an independent FPS.
	// Round absolute boundaries to avoid accumulating GIF timing errors.
	// At speeds above 100 px/s, skip intermediate offsets as necessary.
	for tick := 0; tick < totalTicks; {
		scrollPixels := tick * ScrollSpeed / 100
		nextTick := min((scrollPixels+1)*100/ScrollSpeed, totalTicks)

		frame := prepared.Render(scrollPixels)
		lastIndex := len(animation.Image) - 1
		if lastIndex >= 0 && bytes.Equal(animation.Image[lastIndex].Pix, frame.Pix) {
			animation.Delay[lastIndex] += nextTick - tick
		} else {
			animation.Image = append(animation.Image, frame)
			animation.Delay = append(animation.Delay, nextTick-tick)
			animation.Disposal = append(animation.Disposal, gif.DisposalNone)
		}

		tick = nextTick
	}
	return animation
}
