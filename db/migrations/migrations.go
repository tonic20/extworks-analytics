// Package migrations owns the application schema and River's queue schema.
package migrations

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

//go:embed *.sql
var files embed.FS

func provider(pool *pgxpool.Pool) (*goose.Provider, error) {
	locker, err := lock.NewPostgresSessionLocker(lock.WithLockTimeout(1, 20))
	if err != nil {
		return nil, err
	}
	db := stdlib.OpenDBFromPool(pool)
	p, err := goose.NewProvider(goose.DialectPostgres, db, files, goose.WithSessionLocker(locker))
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return p, nil
}

func Up(ctx context.Context, pool *pgxpool.Pool) (err error) {
	p, err := provider(pool)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, p.Close()) }()
	if _, err = p.Up(ctx); err != nil {
		return fmt.Errorf("application migrations: %w", err)
	}
	m, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return err
	}
	_, err = m.Migrate(ctx, rivermigrate.DirectionUp, nil)
	return err
}

// Status reports each version and returns an error when startup would be unsafe.
func Status(ctx context.Context, pool *pgxpool.Pool, out io.Writer) (err error) {
	p, err := provider(pool)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, p.Close()) }()
	rows, err := p.Status(ctx)
	if err != nil {
		return err
	}
	ready := true
	for _, row := range rows {
		_, _ = fmt.Fprintf(out, "Goose %s %s\n", row.Source.Path, row.State)
		ready = ready && row.State == goose.StateApplied
	}
	m, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return err
	}
	applied, err := m.ExistingVersions(ctx)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "River %d/%d applied\n", len(applied), len(m.AllVersions()))
	validation, err := m.Validate(ctx, nil)
	if err != nil {
		return err
	}
	if !ready || !validation.OK {
		return errors.New("pending migrations")
	}
	return nil
}
