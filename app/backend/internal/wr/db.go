package wr

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Connect retries for up to 30s so the app can start before the database is ready.
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	for i := 0; ; i++ {
		if err = pool.Ping(ctx); err == nil {
			return pool, nil
		}
		if i >= 30 {
			return nil, fmt.Errorf("database not reachable: %w", err)
		}
		time.Sleep(time.Second)
	}
}

// Migrate applies *.sql files from dir in name order, once each. An advisory lock serialises instances.
func Migrate(ctx context.Context, pool *pgxpool.Pool, dir string) error {
	files, _ := filepath.Glob(filepath.Join(dir, "*.sql"))
	if len(files) == 0 {
		return fmt.Errorf("no migrations found in %s", dir)
	}
	sort.Strings(files)
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	pg := conn.Conn().PgConn()
	run := func(sql string) error { _, err := pg.Exec(ctx, sql).ReadAll(); return err }
	if err := run(`select pg_advisory_lock(727272)`); err != nil {
		return err
	}
	defer run(`select pg_advisory_unlock(727272)`)
	if err := run(`create table if not exists schema_migrations (name text primary key, at timestamptz not null default now())`); err != nil {
		return err
	}
	for _, f := range files {
		name := filepath.Base(f)
		var done bool
		if err := conn.QueryRow(ctx, `select exists(select 1 from schema_migrations where name = $1)`, name).Scan(&done); err != nil {
			return err
		}
		if done {
			continue
		}
		body, err := readFile(f)
		if err != nil {
			return err
		}
		if err := run("begin;\n" + body + "\n;insert into schema_migrations(name) values ('" + strings.ReplaceAll(name, "'", "") + "');\ncommit;"); err != nil {
			_ = run(`rollback`)
			return fmt.Errorf("migration %s: %w", name, err)
		}
		log.Printf("migrated %s", name)
	}
	return nil
}
