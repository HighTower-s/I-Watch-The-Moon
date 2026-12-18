// Command moon is the local trading server: 127.0.0.1 only, UI embedded, keys in memory.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"time"

	"moon/internal/adapters/bitkub"
	"moon/internal/adapters/httpapi"
	"moon/internal/adapters/sqlite"
	"moon/internal/config"
	"moon/internal/secret"
	"moon/internal/webui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	cfgPath := flag.String("config", "config.json", "path to the JSON config file (no secrets)")
	dbPath := flag.String("db", "moon.db", "path to the SQLite history file (no secrets)")
	flag.Parse()

	log := slog.New(secret.NewHandler(os.Stderr, slog.LevelInfo))
	cfg, err := config.Load(*cfgPath) // refuses any listen host but 127.0.0.1 (Principle XI)
	if err != nil {
		return err
	}
	ui, err := webui.FS()
	if err != nil {
		return err
	}

	store, err := sqlite.Open(*dbPath, systemClock{})
	if err != nil {
		return err
	}
	defer store.Close()

	var holder *httpapi.Holder
	spent, placed := sessionFuncs(store, cfg, func() time.Time { return holder.ConnectedAt() })
	holder, err = httpapi.NewHolder(spent, placed)
	if err != nil {
		return err
	}
	ex := bitkub.New("https://api.bitkub.com", nil)
	srv := &httpapi.Server{Holder: holder, Balances: ex, SetCreds: ex.SetCredentials}

	httpSrv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           srv.Handler(ui, cfg.Listen),
		ReadHeaderTimeout: 10 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	errc := make(chan error, 1)
	go func() { errc <- httpSrv.ListenAndServe() }()
	log.Info("listening", "url", "http://"+cfg.Listen)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	holder.Disconnect() // drop the key from memory
	if err := httpSrv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
