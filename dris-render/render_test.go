package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/gif"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testFont(test *testing.T) *Font {
	test.Helper()
	font, err := readFont(strings.NewReader("STARTFONT 2.1\nSTARTCHAR Q\nENCODING 63\nDWIDTH 4 0\nBBX 3 7 0 0\nBITMAP\nE0\n20\n40\n40\n00\n40\n00\nENDCHAR\nENDFONT\n"))
	if err != nil {
		test.Fatal(err)
	}
	return font
}
func TestGIF(test *testing.T) {
	font := testFont(test)
	now := time.Now()
	page := Page{Departures: []Departure{{Line: "309", Destination: "Groningen Europapark", Planned: now.Add(3 * time.Minute), Expected: now.Add(5 * time.Minute), FG: white, BG: color.RGBA{12, 34, 56, 255}, Realtime: true}}, Now: now, Ready: true, Count: 1}
	data, err := encodeAnimation(renderAnimation(font, page))
	if err != nil {
		test.Fatal(err)
	}
	decoded, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		test.Fatal(err)
	}
	ticks := 0
	for frameIndex, frame := range decoded.Image {
		for tick := 0; tick < decoded.Delay[frameIndex]; tick += 100 / FPS {
			want := render(font, page, float64(ticks+tick)/100)
			for row := 0; row < 16; row++ {
				for column := 0; column < 64; column++ {
					if frame.At(column, row) != want.At(column, row) {
						test.Fatalf("pixel mismatch %d %d", column, row)
					}
				}
			}
		}
		ticks += decoded.Delay[frameIndex]
	}
	if ticks != PageSeconds*100 || len(decoded.Image) < 2 {
		test.Fatalf("duration %d frames %d", ticks, len(decoded.Image))
	}
}
func TestFeed(test *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/datedpasstime/QBUZZ:23191000":
			writer.Write([]byte(`[{"value":{"OperationDate":"2026-12-14","TargetDepartureTime":"24:05:00","ExpectedDepartureTime":"24:07:00","LinePublicNumber":"309","DestinationName":"Assen"}}]`))
		case "/health":
			writer.Write([]byte(`{"stale":false}`))
		default:
			test.Errorf("unexpected path %s", request.URL.Path)
			writer.WriteHeader(404)
		}
	}))
	defer srv.Close()
	tz, _ := time.LoadLocation("Europe/Amsterdam")
	feed := Feed{Client: srv.Client(), Base: srv.URL, Stops: []string{"QBUZZ:23191000"}, TZ: tz}
	if err := feed.Refresh(context.Background()); err != nil {
		test.Fatal(err)
	}
	if !feed.Ready || feed.Stale || len(feed.Rows) != 1 || feed.Rows[0].Expected.Day() != 15 {
		test.Fatalf("bad feed: %+v", feed)
	}
}

func TestMarqueeWrap(test *testing.T) {
	bitmapMask := mask{width: 100, pixels: make([]bool, 700)}
	bitmapMask.pixels[0] = true
	for _, width := range []int{20, 40} {
		period := bitmapMask.width + ScrollGap
		available := PageSeconds - ScrollPause - 1.0/FPS
		speed := max(ScrollSpeed, float64(period)/available)
		frame := image.NewPaletted(image.Rect(0, 0, 64, 16), color.Palette{black, white})
		marquee(frame, bitmapMask, 0, 0, width, ScrollPause+float64(period-2)/speed)
		if frame.ColorIndexAt(2, 0) != 1 {
			test.Fatal("start of text did not wrap into viewport")
		}
		frame = image.NewPaletted(image.Rect(0, 0, 64, 16), color.Palette{black, white})
		marquee(frame, bitmapMask, 0, 0, width, float64(PageSeconds*FPS-1)/FPS)
		if frame.ColorIndexAt(0, 0) != 1 {
			test.Fatal("cycle did not finish in page")
		}
	}
}
