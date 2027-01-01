package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tonic20/extworks-analytics/db/migrations"
	"github.com/tonic20/extworks-analytics/internal/access"
	"github.com/tonic20/extworks-analytics/internal/admin"
	"github.com/tonic20/extworks-analytics/internal/ingest"
	"github.com/tonic20/extworks-analytics/internal/maintenance"
	"github.com/tonic20/extworks-analytics/internal/mcpserver"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	if len(args) != 1 || (args[0] != "migrate" && args[0] != "status" && args[0] != "serve") {
		return errors.New("usage: analytics migrate | status | serve")
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer pool.Close()
	store := ingest.Store{Pool: pool}
	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := pool.Ping(startup); err != nil {
		return errors.New("cannot reach PostgreSQL")
	}
	if args[0] == "migrate" {
		if err := migrations.Up(startup, pool); err != nil {
			return errors.New("migration failed, check database permissions and schema")
		}
		log.Print("database migrations applied")
		return nil
	}
	if args[0] == "status" {
		return migrations.Status(startup, pool, os.Stdout)
	}
	if err := migrations.Status(startup, pool, io.Discard); err != nil {
		return errors.New("database schema is out of date, run analytics migrate first")
	}
	if err := store.Ready(startup); err != nil {
		return errors.New("database schema unavailable, run analytics migrate first")
	}
	worker, err := maintenance.Start(ctx, pool, os.Getenv("PRUNE_EVENTS") == "true")
	if err != nil {
		return errors.New("cannot start maintenance worker")
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := worker.Stop(stopCtx); err != nil {
			log.Print("maintenance shutdown timed out")
		}
	}()
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return errors.New("invalid PORT")
	}
	bind := "127.0.0.1"
	if os.Getenv("CONTAINER_LISTEN") == "true" {
		if os.Getenv("SITE_HOST") == "" || os.Getenv("API_HOST") == "" || os.Getenv("SITE_HOST") == os.Getenv("API_HOST") {
			return errors.New("distinct SITE_HOST and API_HOST are required")
		}
		bind = "0.0.0.0"
	}
	site := &admin.Site{Pool: pool, Owner: os.Getenv("OWNER_TOKEN")}
	agents, err := configureAgents(ctx, site)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(bind, port))
	if err != nil {
		return err
	}
	collector := ingest.Controlled(store, ingest.Options{OnCommit: site.Reports.EventsChanged})
	handler := routes(site, collector, agents, os.Getenv("SITE_HOST"), os.Getenv("API_HOST"))
	return serve(ctx, listener, handler)
}

func configureAgents(ctx context.Context, site *admin.Site) (http.Handler, error) {
	mode := os.Getenv("MCP_AUTH")
	if mode == "" || mode == "off" {
		return nil, nil
	}
	if len(site.Owner) < 32 {
		return nil, errors.New("MCP requires OWNER_TOKEN with at least 32 characters")
	}
	cfg := mcpserver.Config{Mode: mode, URL: os.Getenv("MCP_URL"), Issuer: os.Getenv("MCP_ISSUER"), JWKS: os.Getenv("MCP_JWKS_URL"), SiteHost: os.Getenv("SITE_HOST"), APIHost: os.Getenv("API_HOST")}
	if origins := os.Getenv("MCP_ORIGINS"); origins != "" {
		cfg.Origins = strings.Split(origins, ",")
	}
	site.Agents = &access.Store{Pool: site.Pool, Owner: sha256.Sum256([]byte(site.Owner))}
	return mcpserver.New(ctx, cfg, site.Agents, &site.Reports)
}

func serve(ctx context.Context, listener net.Listener, handler http.Handler) error {
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	log.Printf("listening on http://%s", listener.Addr())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}
