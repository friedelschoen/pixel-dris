package main

import (
	"context"
	"database/sql"
	"log/slog"
	"strings"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Store struct {
	db *sql.DB
	mu sync.Mutex

	lastPrune time.Time
}

const initScript = `
	CREATE TABLE IF NOT EXISTS records (
		key TEXT PRIMARY KEY,
		updated INTEGER NOT NULL,
		expires INTEGER NOT NULL,
		VALUE TEXT NOT NULL
	) WITHOUT ROWID;

	CREATE INDEX IF NOT EXISTS records_expires ON records (expires);
`

func openStore(path string) (*Store, error) {
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(initScript)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) prune(ctx context.Context) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM records WHERE expires<=?`, time.Now().UnixMilli())
	if err == nil {
		if n, err := res.RowsAffected(); err == nil && n > 0 {
			slog.Info("records pruned", "n", n)
		}
	}
	s.lastPrune = time.Now()
	return err
}

func (s *Store) put(ctx context.Context, recs []Record) error {
	if len(recs) == 0 {
		return nil
	}
	if time.Since(s.lastPrune) > 1*time.Minute {
		s.prune(ctx)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO records VALUES(?,?,?,?) ON CONFLICT(key) DO UPDATE SET updated=excluded.updated,expires=excluded.expires,value=excluded.value WHERE excluded.updated>=records.updated`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	changed := make(map[[2]string]bool)
	for _, r := range recs {
		res, err := stmt.ExecContext(ctx, r.Key, r.Updated, r.Expires, string(r.Value))
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n > 0 {
			changed[[2]string{r.Key}] = true
		}
	}
	tx.Commit()
	return err
}

func (s *Store) get(ctx context.Context, keys ...string) ([]Record, error) {
	out := []Record{}

	if len(keys) == 0 {
		return out, nil
	}

	var placeholders strings.Builder
	args := []any{time.Now().UnixMilli()}
	for i, key := range keys {
		if i > 0 {
			placeholders.WriteString(" OR ")
		}
		placeholders.WriteString("key GLOB ?")
		args = append(args, key+":*")
	}

	args = append(args, 250)

	rows, err := s.db.QueryContext(ctx, `
		SELECT key, updated, expires, value
		FROM records
		WHERE expires > ?
		  AND (`+placeholders.String()+`)
		ORDER BY key, updated DESC
		LIMIT ?
	`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var r Record
		var v string

		if err = rows.Scan(&r.Key, &r.Updated, &r.Expires, &v); err != nil {
			return nil, err
		}

		r.Value = []byte(v)
		out = append(out, r)
	}

	return out, rows.Err()
}
