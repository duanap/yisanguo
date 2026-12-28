// Package room owns P2 private rooms. Each table has one serialized writer.
package room

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/duanap/yisanguo/server/rules"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
)

const schema = `
CREATE TABLE IF NOT EXISTS p2_guests (
 id text PRIMARY KEY, name text NOT NULL, expires timestamptz NOT NULL
);
CREATE TABLE IF NOT EXISTS p2_rooms (
 code text PRIMARY KEY, revision bigint NOT NULL, data bytea NOT NULL,
 updated timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS p2_results (
 match text PRIMARY KEY, result text NOT NULL, finished timestamptz NOT NULL DEFAULT now()
);`

type member struct {
	ID, Name    string
	Ready, Left bool
	Until       int64
}
type record struct {
	Mode                      string
	Code, Match, Pass, Invite string
	Created, Expires, Rev     int64
	Roster                    int64
	Host                      int
	Seats                     [5]member
	State                     json.RawMessage
	Seen                      map[string]string
	Closed                    bool
}

func (d *record) seat(id string) int {
	for i, p := range d.Seats {
		if id != "" && p.ID == id && !p.Left {
			return i + 1
		}
	}
	return 0
}

type store interface{ commit(record, string) error }
type postgres struct{ db *pgxpool.Pool }

// Revision fencing prevents a stale writer overwriting a restored room.
// The archive contains the complete decision log and event stream.
func (p postgres) commit(d record, result string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	b, err := json.Marshal(d)
	if err != nil {
		return err
	}
	tx, err := p.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `INSERT INTO p2_rooms(code,revision,data) VALUES($1,$2,$3)
 ON CONFLICT(code) DO UPDATE SET revision=excluded.revision,data=excluded.data,updated=now()
 WHERE p2_rooms.revision=excluded.revision-1`, d.Code, d.Rev, b)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("room revision mismatch")
	}
	if result != "" {
		_, err = tx.Exec(ctx, "INSERT INTO p2_results(match,result) VALUES($1,$2) ON CONFLICT DO NOTHING", d.Match, result)
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func Open(ctx context.Context, dsn string) (*Server, error) {
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	s := &Server{db: db, rooms: map[string]*table{}, tickets: map[string]ticket{}, limits: map[string]bucket{}}
	if err = s.load(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}
func (s *Server) load(ctx context.Context) error {
	if _, err := s.db.Exec(ctx, schema); err != nil {
		return err
	}
	rows, err := s.db.Query(ctx, "SELECT data FROM p2_rooms")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var b []byte
		if err = rows.Scan(&b); err != nil {
			return err
		}
		var d record
		if err = json.Unmarshal(b, &d); err != nil {
			return err
		}
		// Keep the number reserved even for archived rooms.
		if d.Closed {
			s.rooms[d.Code] = &table{d: record{Code: d.Code, Closed: true}}
			continue
		}
		t := &table{d: d, store: postgres{s.db}, base: time.Now()}
		if !validMode(d.Mode) {
			t.failed = true
		} else if len(d.State) > 0 {
			t.g, err = rules.Restore(d.State)
			if err != nil || t.g.Mode() != d.Mode {
				t.failed = true
			}
		} else {
			t.reset()
			for i, p := range d.Seats {
				t.d.Seats[i].Ready = false
				if p.ID != "" && p.Until == 0 {
					t.d.Seats[i].Until = time.Now().Add(time.Minute).UnixMilli()
				}
			}
		}
		s.rooms[d.Code] = t
	}
	return rows.Err()
}
