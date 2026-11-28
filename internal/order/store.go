package order

import (
	"context"
	"crypto/sha256"
	"errors"
	"strconv"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	db    *pgxpool.Pool
	mu    sync.RWMutex
	cache map[string]string
}

func Load(ctx context.Context, db *pgxpool.Pool) (*Store, error) {
	s := &Store{db: db, cache: make(map[string]string)}
	rows, err := db.Query(ctx, `SELECT order_uid, payload::text FROM orders`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, payload string
		if err := rows.Scan(&id, &payload); err != nil {
			return nil, err
		}
		s.cache[id] = payload
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Get(id string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	payload, ok := s.cache[id]
	return payload, ok
}

func (s *Store) Size() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.cache)
}

// Put preserves the first version of an immutable order.
func (s *Store) Put(ctx context.Context, id string, data []byte) (conflict bool, err error) {
	var payload string
	err = s.db.QueryRow(ctx, `
		INSERT INTO orders (order_uid, payload) VALUES ($1, $2::jsonb)
		ON CONFLICT (order_uid) DO NOTHING RETURNING payload::text`, id, string(data)).Scan(&payload)
	if errors.Is(err, pgx.ErrNoRows) {
		err = s.db.QueryRow(ctx, `
			SELECT payload::text, payload <> $2::jsonb FROM orders WHERE order_uid = $1`,
			id, string(data)).Scan(&payload, &conflict)
	}
	if err != nil {
		return false, err
	}
	s.mu.Lock()
	s.cache[id] = payload
	s.mu.Unlock()
	return conflict, nil
}

func (s *Store) Reject(ctx context.Context, subject string, sequence uint64, data []byte, reason string) error {
	sum := sha256.Sum256(data)
	if data == nil {
		data = []byte{}
	}
	_, err := s.db.Exec(ctx, `
		INSERT INTO rejected_messages (subject, sequence, payload_hash, payload, reason)
		VALUES ($1, $2::text::numeric, $3, $4, $5) ON CONFLICT DO NOTHING`,
		subject, strconv.FormatUint(sequence, 10), sum[:], data, reason)
	return err
}

func InvalidForJSONB(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	switch pgErr.Code {
	case "22P02", "22P05", "22003", "22021":
		return true
	}
	return false
}
