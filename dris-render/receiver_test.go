package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"strings"
	"testing"
	"time"
)

func TestTerminalReceiver(test *testing.T) {
	var output bytes.Buffer
	receiver := &TerminalReceiver{Output: &output}
	ctx := context.Background()
	if err := receiver.Connect(ctx); err != nil {
		test.Fatal(err)
	}
	frame := image.NewPaletted(image.Rect(0, 0, 1, 2), color.Palette{amber, red})
	frame.SetColorIndex(0, 1, 1)
	animation := &gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{1, 2}}
	if duration := animationDuration(animation); duration != 30*time.Millisecond {
		test.Fatalf("unexpected duration: %s", duration)
	}
	started := time.Now()
	if err := receiver.Send(ctx, animation); err != nil {
		test.Fatal(err)
	}
	if time.Since(started) < 30*time.Millisecond {
		test.Fatal("playback ended prematurely")
	}
	if err := receiver.Close(); err != nil {
		test.Fatal(err)
	}
	expected := "\x1b[38;2;255;181;46m\x1b[48;2;255;68;68m▀"
	if strings.Count(output.String(), expected) != 2 {
		test.Fatal("incorrect terminal frames or colors")
	}
	if !strings.HasSuffix(output.String(), "\x1b[0m\x1b[?25h\x1b[?1049l") {
		test.Fatal("terminal not restored")
	}
	canceledContext, cancel := context.WithCancel(ctx)
	cancel()
	if err := receiver.Send(canceledContext, animation); !errors.Is(err, context.Canceled) {
		test.Fatalf("expected cancellation, got %v", err)
	}
}
