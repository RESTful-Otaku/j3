// Command j3d runs the J3 venue server and manages local demo data.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/restful-otaku/j3/internal/api"
	"github.com/restful-otaku/j3/internal/config"
	"github.com/restful-otaku/j3/internal/db"
	"github.com/restful-otaku/j3/internal/seed"
	"github.com/restful-otaku/j3/internal/simulator"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "seed":
			must(seedCommand(os.Args[2:], false))
			return
		case "reset":
			must(seedCommand(os.Args[2:], true))
			return
		case "simulate":
			must(simulateCommand(os.Args[2:]))
			return
		case "stress":
			must(stressCommand(os.Args[2:]))
			return
		}
	}
	serve()
}

func serve() {
	cfg := config.Load()
	addr := flag.String("addr", cfg.Addr, "listen address")
	dbPath := flag.String("db", cfg.DBPath, "SQLite database path")
	version := flag.String("version", cfg.Version, "build version")
	seedDemo := flag.Bool("seed", cfg.SeedDemo, "ensure demo data exists on boot")
	seedScale := flag.String("scale", cfg.SeedScale, "demo tournament size: small|local, medium|regional, large|international")
	flag.Parse()

	store, err := db.Open(*dbPath)
	must(err)
	defer store.Close()

	generatedOwnerPassword, err := seed.EnsureOwner(store, cfg, *seedDemo)
	must(err)
	if generatedOwnerPassword != "" {
		log.Printf("J3 owner admin created with a generated one-time password: %s", generatedOwnerPassword)
		log.Printf("Sign in as %s, then change it at /login", cfg.OwnerEmail)
	}

	if *seedDemo {
		scale, err := seed.ParseScale(*seedScale)
		must(err)
		must(seed.EnsureScale(store, scale))
		log.Printf("demo data ready (%s tournament)", scale)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	venue := api.New(store, *version)
	venue.StartClock(ctx)
	// Requests (notably SSE displays) derive from this base context; cancelling
	// it lets Shutdown finish immediately instead of waiting for streams.
	baseCtx, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()
	server := &http.Server{
		Addr:              *addr,
		Handler:           venue.Handler(),
		BaseContext:       func(net.Listener) context.Context { return baseCtx },
		ReadHeaderTimeout: cfg.Timeout,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    1 << 20,
		// WriteTimeout stays 0: SSE streams must never be cut off.
	}
	go func() {
		log.Printf("J3 venue server listening on %s (db: %s)", *addr, *dbPath)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("serve: %v", err)
			server.Close()
			return
		}
	}()

	<-ctx.Done()
	cancelBase()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Timeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

func seedCommand(args []string, reset bool) error {
	cfg := config.Load()
	flags := flag.NewFlagSet("seed", flag.ContinueOnError)
	dbPath := flags.String("db", cfg.DBPath, "SQLite database path")
	full := flags.Bool("full", false, "seed a complete verifiable tournament")
	okami := flags.Bool("okami", true, "seed the Okami Jiu Jitsu Challenger demo")
	scaleRaw := flags.String("scale", cfg.SeedScale, "generic demo size: small|local, medium|regional, large|international")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if reset {
		for _, path := range []string{*dbPath, *dbPath + "-wal", *dbPath + "-shm"} {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("remove %s: %w", path, err)
			}
		}
	}
	store, err := db.Open(*dbPath)
	if err != nil {
		return err
	}
	defer store.Close()
	scale, err := seed.ParseScale(*scaleRaw)
	if err != nil {
		return err
	}
	// When a non-default size is requested, don't also seed the fixed-size
	// Okami showcase: it would become the newest event and hide the scaled one.
	okamiSet := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "okami" {
			okamiSet = true
		}
	})
	if !okamiSet && scale != seed.ScaleMedium {
		*okami = false
	}
	if err := seed.EnsureScale(store, scale); err != nil {
		return err
	}
	log.Printf("generic demo tournament seeded at %s scale", scale)
	if *okami {
		if err := seed.EnsureOkami(store); err != nil {
			return err
		}
		log.Printf("Okami Jiu Jitsu Challengers Tournament 2027 seeded (mid-event)")
	}
	if *full {
		if err := seed.EnsureFull(store); err != nil {
			return err
		}
		log.Printf("full tournament seeded")
	}
	log.Printf("demo data ready in %s", *dbPath)
	return nil
}

// simulateCommand emits the same deterministic snapshot as the public demo
// endpoint, so QA containers can generate a tournament without curl or jq.
func simulateCommand(args []string) error {
	flags := flag.NewFlagSet("simulate", flag.ContinueOnError)
	seed := flags.Int64("seed", 42, "simulation seed")
	fighters := flags.Int("fighters", 50, "number of fighters")
	scale := flags.String("scale", "", "tournament size shortcut: small|local (12), medium|regional (50), large|international (200)")
	out := flags.String("out", "", "write JSON snapshot to this file (default: stdout)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	applyScale(flags, *scale, fighters)
	result := simulator.Run(*seed, *fighters)
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if *out == "" {
		_, err = os.Stdout.Write(data)
		return err
	}
	if dir := filepath.Dir(*out); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(*out, data, 0o644)
}

// stressCommand runs an extended deterministic multi-user simulation test.
func stressCommand(args []string) error {
	flags := flag.NewFlagSet("stress", flag.ContinueOnError)
	seed := flags.Int64("seed", 42, "simulation seed")
	fighters := flags.Int("fighters", 50, "number of fighters")
	users := flags.Int("users", 8, "number of concurrent synthetic users")
	mutations := flags.Int("mutations", 0, "number of synthetic mutations (0=steps*users)")
	steps := flags.Int("steps", 64, "number of simulated steps (hours of use compressed)")
	scale := flags.String("scale", "", "tournament size shortcut: small|local (12), medium|regional (50), large|international (200)")
	out := flags.String("out", "", "write JSON to file (default stdout)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	applyScale(flags, *scale, fighters)
	result := simulator.RunExtended(*seed, *fighters, *users, *mutations, *steps)
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if *out == "" {
		_, err = os.Stdout.Write(data)
		return err
	}
	if dir := filepath.Dir(*out); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(*out, data, 0o644)
}

// applyScale turns a plain-language tournament size into a fighter count,
// unless the caller passed -fighters explicitly (an explicit count wins).
func applyScale(flags *flag.FlagSet, scale string, fighters *int) {
	if strings.TrimSpace(scale) == "" {
		return
	}
	explicit := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "fighters" {
			explicit = true
		}
	})
	if explicit {
		return
	}
	switch strings.ToLower(strings.TrimSpace(scale)) {
	case "small", "local", "s":
		*fighters = 12
	case "large", "international", "l":
		*fighters = 200
	default: // medium / regional
		*fighters = 50
	}
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
