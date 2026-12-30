package main

import (
	"context"
	"flag"
	"fmt"
	"image/gif"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/friedelschoen/pixel-dris/dris-render/bdffont"
	"tinygo.org/x/bluetooth"

	"golang.org/x/image/font"
	"golang.org/x/image/font/plan9font"
)

func loadFont(fontpath string) (font.Face, error) {
	switch strings.ToLower(filepath.Ext(fontpath)) {
	case ".bdf":
		file, err := os.Open(fontpath)
		if err != nil {
			return nil, err
		}
		defer file.Close()

		return bdffont.Decode(file)

	case ".font":
		data, err := os.ReadFile(fontpath)
		if err != nil {
			return nil, err
		}

		directory := filepath.Dir(fontpath)
		return plan9font.ParseFont(data,
			func(filename string) ([]byte, error) {
				return os.ReadFile(
					filepath.Join(directory, filename),
				)
			},
		)

	default:
		return nil, fmt.Errorf(
			"unsupported font format: %q",
			filepath.Ext(fontpath),
		)
	}
}

func run() error {
	fontPath := flag.String("font", "", "Path to font file (BDF, TTF, OTF or Plan 9)")
	stops := flag.String("stops", "", "Comma-separated stop identifiers (OWNER:POINT)")
	adapter := flag.String("adapter", "", "Bluetooth adapter to the display")
	address := flag.String("address", "", "Bluetooth address of the display")
	gifPath := flag.String("gif", "", "Write rendered animations to a GIF file")
	verbose := flag.Bool("verbose", false, "Enable debug logging")
	help := flag.Bool("help", false, "Show usage information and exit")
	flag.Parse()

	if *fontPath == "" || *stops == "" || flag.NArg() != 1 {
		flag.Usage()
		return nil
	}

	if *help {
		flag.Usage()
		return nil
	}
	if *verbose {
		slog.SetLogLoggerLevel(slog.LevelDebug)
	}

	if *adapter != "" {
		bluetooth.DefaultAdapter = bluetooth.NewAdapter(*adapter)
	}

	keys := []string{}
	seen := map[string]bool{}
	for _, key := range strings.Split(*stops, ",") {
		key = strings.TrimSpace(key)
		owner, point, ok := strings.Cut(key, ":")
		if !ok || owner == "" || point == "" || strings.ContainsAny(key, "/ \t\r\n*?[]") || strings.Contains(point, ":") {
			return fmt.Errorf("invalid stop %q", key)
		}
		if !seen[key] {
			keys = append(keys, key)
			seen[key] = true
		}
	}
	if len(keys) > 128 {
		return fmt.Errorf("too many stops")
	}
	font, err := loadFont(*fontPath)
	if err != nil {
		return err
	}
	tz, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		return err
	}
	base := strings.TrimRight(flag.Arg(0), "/")
	if !strings.Contains(base, "://") {
		base = "http://" + base
	}
	feed := &Feed{Client: &http.Client{Timeout: 5 * time.Second}, Base: base, Stops: keys, TZ: tz, Stale: true}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	var receiver Receiver
	if *address != "" {
		receiver = &BluetoothReceiver{Address: *address}
	} else {
		logFile, err := os.OpenFile("dris-render.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		defer logFile.Close()
		slog.SetDefault(slog.New(slog.NewTextHandler(logFile, nil)))
		receiver = &TerminalReceiver{Output: os.Stdout}
	}
	defer receiver.Close()

	if *gifPath != "" {
		receiver = &FileReceiver{Parent: receiver, Path: *gifPath}
	}

	pageIndex := -1

	ticker := time.NewTicker(PageSeconds * time.Second)
	defer ticker.Stop()

	first := true
	for ctx.Err() == nil {
		var animation *gif.GIF

		if err := receiver.Connect(ctx); err != nil {
			if ctx.Err() != nil {
				return nil
			}

			if *address == "" {
				return err
			}

			slog.Warn("Bluetooth connect", "error", err)
		} else {
			if err := feed.Refresh(ctx); err != nil {
				slog.Warn("drisd", "error", err)
			}

			if ctx.Err() != nil {
				return nil
			}

			now := time.Now().In(tz)
			departures := feed.Upcoming(now)

			pageCount := max(1, (len(departures)+1)/2)
			pageIndex = (pageIndex + 1) % pageCount

			page := Page{
				Departures: departures[pageIndex*2 : min(len(departures), pageIndex*2+2)],
				Now:        now,
				Stale:      feed.Stale,
				Ready:      feed.Ready,
				Index:      pageIndex,
				Count:      pageCount,
			}

			animation = renderAnimation(font, page)
		}

		if !first || animation == nil {
			select {
			case <-ticker.C:
			case <-ctx.Done():
				return nil
			}
		}

		if animation == nil {
			continue
		}

		if err := receiver.Send(ctx, animation); err != nil {
			if ctx.Err() != nil {
				return nil
			}

			if *address == "" {
				return err
			}

			slog.Warn("Bluetooth upload", "error", err)
			continue
		}

		if first {
			ticker.Reset(PageSeconds * time.Second)
			first = false
		}
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
