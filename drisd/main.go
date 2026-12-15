package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/go-zeromq/zmq4"
)

func receiveMessage(ctx context.Context, sock zmq4.Socket, s *Store, last *atomic.Int64) error {
	msg, err := sock.Recv()
	if err != nil {
		return err
	}
	if len(msg.Frames) != 2 {
		return nil
	}
	slog.Debug("received message", "topic", string(msg.Frames[0]), "msgsize", len(msg.Frames[1]))
	zr, err := gzip.NewReader(bytes.NewReader(msg.Frames[1]))
	if err != nil {
		slog.Warn("gzip", "error", err)
		return nil
	}
	defer zr.Close()

	now := time.Now()
	recs, err := parseCTX(zr)
	if err != nil {
		slog.Warn("parse", "error", err)
		return nil
	}
	if err = s.put(ctx, recs); err != nil {
		return err
	}
	if len(recs) > 0 {
		last.Store(now.Unix())
	}
	return nil
}

func receive(ctx context.Context, endpoint, topic string, s *Store, last *atomic.Int64) error {
	sock := zmq4.NewSub(ctx)
	defer sock.Close()
	if err := sock.SetOption(zmq4.OptionSubscribe, topic); err != nil {
		return err
	}
	if err := sock.Dial(endpoint); err != nil {
		return err
	}
	slog.Info("NDOV connected", "endpoint", endpoint)
	for {
		if err := receiveMessage(ctx, sock, s, last); err != nil {
			return err
		}
	}
}

type Health struct {
	Stale       bool  `json:"stale"`
	LastMessage int64 `json:"last_message"`
}

func handlers(s *Store, last *atomic.Int64) *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		t := last.Load()
		health := Health{Stale: t == 0 || time.Now().Unix()-t > 120, LastMessage: t}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).
			Encode(health)
	})

	mux.HandleFunc("GET /{namespace}/{key}", func(w http.ResponseWriter, r *http.Request) {
		ns := strings.ToUpper(r.PathValue("namespace"))
		keys := strings.Split(r.PathValue("key"), ",")

		for i, key := range keys {
			keys[i] = ns + ":" + key
		}

		v, err := s.get(r.Context(), keys...)
		if err != nil {
			slog.Error("storage error", "err", err)
			http.Error(w, "storage error", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).
			Encode(v)
	})
	return mux
}

func run() error {
	listen := flag.String("listen", "127.0.0.1:8080", "HTTP server listen address")
	database := flag.String("database", "dris.db", "Path to the SQLite database")
	endpoint := flag.String("endpoint", "tcp://pubsub.besteffort.ndovloket.nl:7817", "ZeroMQ publisher endpoint")
	topic := flag.String("topic", "/", "ZeroMQ subscription topic prefix")
	verbose := flag.Bool("verbose", false, "Enable debug logging")
	help := flag.Bool("help", false, "Show usage information and exit")
	flag.Parse()

	if *help {
		flag.Usage()
		return nil
	}
	if *verbose {
		slog.SetLogLoggerLevel(slog.LevelDebug)
	}

	s, err := openStore(*database)
	if err != nil {
		return err
	}
	defer s.db.Close()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	var last atomic.Int64

	srv := &http.Server{Addr: *listen, Handler: handlers(s, &last)}
	defer srv.Close()
	go srv.ListenAndServe()
	slog.Info("HTTP listening", "address", *listen)

	for {
		if err := receive(ctx, *endpoint, *topic, s, &last); err != nil && ctx.Err() == nil {
			slog.Warn("NDOV reconnect", "error", err)
		}
		if ctx.Err() != nil {
			break
		}
		select {
		case <-time.After(3 * time.Second):
		}
	}
	<-ctx.Done()

	shutctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	srv.Shutdown(shutctx)
	slog.Info("Goodbye")
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	return err
}

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}
