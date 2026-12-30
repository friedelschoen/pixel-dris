package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/gif"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/yyewolf/go-ipxl"
)

// recv consumes one complete page animation. Send blocks for one playback
// cycle (plus any transport overhead). Connect and Close are idempotent.
type Receiver interface {
	io.Closer

	Connect(ctx context.Context) error
	Send(ctx context.Context, animation *gif.GIF) error
}

func animationDuration(animation *gif.GIF) time.Duration {
	var duration time.Duration
	for _, delay := range animation.Delay {
		duration += time.Duration(delay) * 10 * time.Millisecond
	}
	return duration
}

type TerminalReceiver struct {
	Output    io.Writer
	connected bool

	mu        sync.Mutex
	animation *gif.GIF
	frame     int
}

func terminalFrame(output io.Writer, frame image.Image) error {
	var buffer strings.Builder
	bounds := frame.Bounds()
	for row := bounds.Min.Y; row < bounds.Max.Y; row += 2 {
		fmt.Fprintf(&buffer, "\x1b[%d;1H", (row-bounds.Min.Y)/2+1)
		for column := bounds.Min.X; column < bounds.Max.X; column++ {
			redTop, greenTop, blueTop, _ := frame.At(column, row).RGBA()
			redBottom, greenBottom, blueBottom, _ := frame.At(column, row+1).RGBA()
			fmt.Fprintf(&buffer, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀", redTop>>8, greenTop>>8, blueTop>>8, redBottom>>8, greenBottom>>8, blueBottom>>8)
		}
		buffer.WriteString("\x1b[0m")
	}
	_, err := io.WriteString(output, buffer.String())
	return err
}

func (recv *TerminalReceiver) loop() {
	for recv.connected {
		if recv.animation == nil {
			continue
		}

		recv.mu.Lock()
		recv.frame %= len(recv.animation.Image)
		if err := terminalFrame(recv.Output, recv.animation.Image[recv.frame]); err != nil {
			slog.Warn("terminal frame", "err", err)
			time.Sleep(1 * time.Second)
		}
		sleep := time.Duration(10*recv.animation.Delay[recv.frame]) * time.Millisecond
		recv.frame++
		recv.mu.Unlock()
		time.Sleep(sleep)
	}
}

func (recv *TerminalReceiver) Connect(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if recv.connected {
		return nil
	}
	_, err := io.WriteString(recv.Output, "\x1b[?1049h\x1b[2J\x1b[H\x1b[?25l")
	if err == nil {
		recv.connected = true
	}
	go recv.loop()
	return err
}

func (recv *TerminalReceiver) Close() error {
	recv.connected = false
	io.WriteString(recv.Output, "\x1b[0m\x1b[?25h\x1b[?1049l")
	return nil
}

// Send plays full frames directly, without GIF encoding or decoding. Absolute
// deadlines avoid accumulating terminal drawing overhead over the page.
func (recv *TerminalReceiver) Send(ctx context.Context, animation *gif.GIF) error {
	if animation == nil || len(animation.Image) == 0 || len(animation.Image) != len(animation.Delay) {
		return fmt.Errorf("invalid animation")
	}
	recv.mu.Lock()
	recv.animation = animation
	recv.frame = 0
	recv.mu.Unlock()
	return nil
}

type FileReceiver struct {
	Parent Receiver
	Path   string
}

func (recv *FileReceiver) Connect(ctx context.Context) error {
	if recv.Parent == nil {
		return ctx.Err()
	}
	return recv.Parent.Connect(ctx)
}

func (recv *FileReceiver) Close() error {
	if recv.Parent == nil {
		return nil
	}
	return recv.Parent.Close()
}

func (recv *FileReceiver) Send(ctx context.Context, animation *gif.GIF) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := os.Create(recv.Path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := gif.EncodeAll(f, animation); err != nil {
		return err
	}
	slog.Info("GIF written", "path", recv.Path)
	if recv.Parent == nil {
		return nil
	}
	return recv.Parent.Send(ctx, animation)
}

type BluetoothReceiver struct {
	Address string
	client  ipxl.Display
}

func (recv *BluetoothReceiver) Connect(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if recv.client != nil {
		return nil
	}
	client := ipxl.NewDisplay(recv.Address)
	if err := client.Connect(ctx); err != nil {
		return err
	}
	recv.client = client
	return nil
}

func (recv *BluetoothReceiver) Close() error {
	if recv.client != nil {
		recv.client.Disconnect()
		recv.client = nil
	}
	return nil
}

func (recv *BluetoothReceiver) Send(ctx context.Context, animation *gif.GIF) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if recv.client == nil {
		return fmt.Errorf("Bluetooth recv is not connected")
	}
	var buffer bytes.Buffer
	if err := gif.EncodeAll(&buffer, animation); err != nil {
		return err
	}
	if err := recv.client.SendGIF(ctx, buffer.Bytes()); err != nil {
		return err
	}
	slog.Info("GIF uploaded", "bytes", buffer.Len())
	return nil
}
