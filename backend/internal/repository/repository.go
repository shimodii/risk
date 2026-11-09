// Package repository contains all PostgreSQL access. Every query uses bind
// parameters; no SQL is built from user input.
package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"territory-conquest/internal/game"
)

// Errors returned by the repository.
var (
	ErrNotFound  = errors.New("not found")
	ErrConflict  = errors.New("conflict")
	ErrDuplicate = errors.New("duplicate")
)

// DBTX is satisfied by both the pool and a transaction.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults
}

// Store is the entry point to the database.
type Store struct {
	pool *pgxpool.Pool
}

// New creates a Store.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// Q returns queries running outside of a transaction.
func (s *Store) Q() *Queries { return &Queries{db: s.pool} }

// Ping checks database connectivity.
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// Tx runs fn inside a transaction, committing on success.
func (s *Store) Tx(ctx context.Context, fn func(q *Queries) error) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	if err := fn(&Queries{db: tx}); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}

// Queries groups all statements; it runs against the pool or a transaction.
type Queries struct {
	db DBTX
}

// ---------------------------------------------------------------- players ---

// Player is a guest identity.
type Player struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// CreatePlayer inserts a new guest.
func (q *Queries) CreatePlayer(ctx context.Context, id, name string, tokenHash []byte) (Player, error) {
	p := Player{ID: id, Name: name}
	err := q.db.QueryRow(ctx,
		`INSERT INTO players (id, name, token_hash) VALUES ($1, $2, $3) RETURNING created_at`,
		id, name, tokenHash).Scan(&p.CreatedAt)
	return p, err
}

// PlayerByTokenHash finds a guest by session token hash, ignoring sessions
// idle for longer than ttl.
func (q *Queries) PlayerByTokenHash(ctx context.Context, hash []byte, ttl time.Duration) (Player, error) {
	var p Player
	err := q.db.QueryRow(ctx,
		`UPDATE players SET last_seen_at = now()
		 WHERE token_hash = $1 AND last_seen_at > now() - make_interval(secs => $2)
		 RETURNING id, name, created_at`, hash, ttl.Seconds()).Scan(&p.ID, &p.Name, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// RenamePlayer changes a guest's display name.
func (q *Queries) RenamePlayer(ctx context.Context, id, name string) error {
	_, err := q.db.Exec(ctx, `UPDATE players SET name = $2 WHERE id = $1`, id, name)
	return err
}

// ------------------------------------------------------------------ rooms ---

// RoomSettings are host-controlled options stored with the room.
type RoomSettings struct {
	SetupArmiesPerTurn int  `json:"setup_armies_per_turn"`
	WildCards          bool `json:"wild_cards"`
}

// Room is a lobby / game container identified by its invitation code.
type Room struct {
	Code          string       `json:"code"`
	HostID        string       `json:"host_id"`
	Visibility    string       `json:"visibility"`
	Status        string       `json:"status"`
	MaxPlayers    int          `json:"max_players"`
	Settings      RoomSettings `json:"settings"`
	CurrentGameID *string      `json:"current_game_id"`
	CreatedAt     time.Time    `json:"created_at"`
	UpdatedAt     time.Time    `json:"updated_at"`
}

// RoomPlayer is a member of a room.
type RoomPlayer struct {
	PlayerID string    `json:"player_id"`
	Name     string    `json:"name"`
	Color    string    `json:"color"`
	Ready    bool      `json:"ready"`
	Seat     int       `json:"seat"`
	JoinedAt time.Time `json:"joined_at"`
}

const roomColumns = `code, host_id, visibility, status, max_players, settings, current_game_id, created_at, updated_at`

func scanRoom(row pgx.Row) (Room, error) {
	var r Room
	var settings []byte
	err := row.Scan(&r.Code, &r.HostID, &r.Visibility, &r.Status, &r.MaxPlayers, &settings, &r.CurrentGameID, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(settings, &r.Settings); err != nil {
		return r, fmt.Errorf("decode room settings: %w", err)
	}
	return r, nil
}

// CreateRoom inserts a room. It returns ErrDuplicate if the code is taken.
func (q *Queries) CreateRoom(ctx context.Context, r Room) (Room, error) {
	settings, err := json.Marshal(r.Settings)
	if err != nil {
		return r, err
	}
	out, err := scanRoom(q.db.QueryRow(ctx,
		`INSERT INTO rooms (code, host_id, visibility, status, max_players, settings)
		 VALUES ($1, $2, $3, 'lobby', $4, $5) ON CONFLICT (code) DO NOTHING
		 RETURNING `+roomColumns,
		r.Code, r.HostID, r.Visibility, r.MaxPlayers, settings))
	if errors.Is(err, ErrNotFound) {
		return r, ErrDuplicate
	}
	return out, err
}

// GetRoom loads a room.
func (q *Queries) GetRoom(ctx context.Context, code string) (Room, error) {
	return scanRoom(q.db.QueryRow(ctx, `SELECT `+roomColumns+` FROM rooms WHERE code = $1`, code))
}

// LockRoom loads a room with a row lock (inside a transaction).
func (q *Queries) LockRoom(ctx context.Context, code string) (Room, error) {
	return scanRoom(q.db.QueryRow(ctx, `SELECT `+roomColumns+` FROM rooms WHERE code = $1 FOR UPDATE`, code))
}

// UpdateRoom persists mutable room fields.
func (q *Queries) UpdateRoom(ctx context.Context, r Room) error {
	settings, err := json.Marshal(r.Settings)
	if err != nil {
		return err
	}
	_, err = q.db.Exec(ctx,
		`UPDATE rooms SET host_id = $2, visibility = $3, status = $4, max_players = $5, settings = $6,
		 current_game_id = $7, updated_at = now() WHERE code = $1`,
		r.Code, r.HostID, r.Visibility, r.Status, r.MaxPlayers, settings, r.CurrentGameID)
	return err
}

// DeleteRoom removes a room and everything attached to it.
func (q *Queries) DeleteRoom(ctx context.Context, code string) error {
	_, err := q.db.Exec(ctx, `DELETE FROM rooms WHERE code = $1`, code)
	return err
}

// PublicRoomSummary is a row of the public room browser.
type PublicRoomSummary struct {
	Code        string    `json:"code"`
	HostName    string    `json:"host_name"`
	PlayerCount int       `json:"player_count"`
	MaxPlayers  int       `json:"max_players"`
	CreatedAt   time.Time `json:"created_at"`
}

// ListPublicRooms returns open public lobbies.
func (q *Queries) ListPublicRooms(ctx context.Context, limit int) ([]PublicRoomSummary, error) {
	rows, err := q.db.Query(ctx,
		`SELECT r.code, h.name, count(rp.player_id)::int, r.max_players, r.created_at
		 FROM rooms r
		 JOIN players h ON h.id = r.host_id
		 LEFT JOIN room_players rp ON rp.room_code = r.code
		 WHERE r.visibility = 'public' AND r.status = 'lobby'
		 GROUP BY r.code, h.name
		 HAVING count(rp.player_id) BETWEEN 1 AND r.max_players - 1
		 ORDER BY r.updated_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (PublicRoomSummary, error) {
		var s PublicRoomSummary
		err := row.Scan(&s.Code, &s.HostName, &s.PlayerCount, &s.MaxPlayers, &s.CreatedAt)
		return s, err
	})
}

// RoomPlayers lists room members ordered by seat.
func (q *Queries) RoomPlayers(ctx context.Context, code string) ([]RoomPlayer, error) {
	rows, err := q.db.Query(ctx,
		`SELECT rp.player_id, p.name, rp.color, rp.ready, rp.seat, rp.joined_at
		 FROM room_players rp JOIN players p ON p.id = rp.player_id
		 WHERE rp.room_code = $1 ORDER BY rp.seat`, code)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (RoomPlayer, error) {
		var p RoomPlayer
		err := row.Scan(&p.PlayerID, &p.Name, &p.Color, &p.Ready, &p.Seat, &p.JoinedAt)
		return p, err
	})
}

// AddRoomPlayer adds a member.
func (q *Queries) AddRoomPlayer(ctx context.Context, code, playerID, color string, seat int) error {
	_, err := q.db.Exec(ctx,
		`INSERT INTO room_players (room_code, player_id, color, seat) VALUES ($1, $2, $3, $4)`,
		code, playerID, color, seat)
	return err
}

// RemoveRoomPlayer removes a member.
func (q *Queries) RemoveRoomPlayer(ctx context.Context, code, playerID string) error {
	_, err := q.db.Exec(ctx, `DELETE FROM room_players WHERE room_code = $1 AND player_id = $2`, code, playerID)
	return err
}

// SetReady updates a member's readiness.
func (q *Queries) SetReady(ctx context.Context, code, playerID string, ready bool) error {
	_, err := q.db.Exec(ctx, `UPDATE room_players SET ready = $3 WHERE room_code = $1 AND player_id = $2`, code, playerID, ready)
	return err
}

// ResetReady clears readiness for every member.
func (q *Queries) ResetReady(ctx context.Context, code string) error {
	_, err := q.db.Exec(ctx, `UPDATE room_players SET ready = false WHERE room_code = $1`, code)
	return err
}

// SetColor changes a member's color. The unique constraint guards races.
func (q *Queries) SetColor(ctx context.Context, code, playerID, color string) error {
	_, err := q.db.Exec(ctx, `UPDATE room_players SET color = $3 WHERE room_code = $1 AND player_id = $2`, code, playerID, color)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrConflict
	}
	return err
}

// ActiveRoom is a room the player belongs to that is not finished.
type ActiveRoom struct {
	Code   string `json:"code"`
	Status string `json:"status"`
}

// ActiveRoomsForPlayer lists the player's open rooms, most recent first.
func (q *Queries) ActiveRoomsForPlayer(ctx context.Context, playerID string) ([]ActiveRoom, error) {
	rows, err := q.db.Query(ctx,
		`SELECT r.code, r.status FROM room_players rp JOIN rooms r ON r.code = rp.room_code
		 WHERE rp.player_id = $1 AND r.status IN ('lobby', 'in_game')
		 ORDER BY r.updated_at DESC LIMIT 5`, playerID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ActiveRoom, error) {
		var a ActiveRoom
		err := row.Scan(&a.Code, &a.Status)
		return a, err
	})
}

// ------------------------------------------------------------------ games ---

// GameRecord is a persisted game.
type GameRecord struct {
	ID       string
	RoomCode string
	Status   string
	State    *game.State
	Version  int64
	NextSeq  int
}

// CreateGame inserts a new game with its initial state.
func (q *Queries) CreateGame(ctx context.Context, roomCode string, s *game.State) error {
	body, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = q.db.Exec(ctx,
		`INSERT INTO games (id, room_code, status, phase, turn, current_player_id, state, version, started_at)
		 VALUES ($1, $2, 'active', $3, $4, $5, $6, 1, $7)`,
		s.ID, roomCode, s.Phase, s.Turn, currentPlayerID(s), body, s.StartedAt)
	if err != nil {
		return err
	}
	return q.writeProjections(ctx, s)
}

// GetGame loads a game and the next event sequence number.
func (q *Queries) GetGame(ctx context.Context, id string) (GameRecord, error) {
	var g GameRecord
	var body []byte
	err := q.db.QueryRow(ctx,
		`SELECT g.id, g.room_code, g.status, g.state, g.version,
		        COALESCE((SELECT max(seq) FROM game_events e WHERE e.game_id = g.id), 0) + 1
		 FROM games g WHERE g.id = $1`, id).Scan(&g.ID, &g.RoomCode, &g.Status, &body, &g.Version, &g.NextSeq)
	if errors.Is(err, pgx.ErrNoRows) {
		return g, ErrNotFound
	}
	if err != nil {
		return g, err
	}
	g.State = &game.State{}
	if err := json.Unmarshal(body, g.State); err != nil {
		return g, fmt.Errorf("decode game state: %w", err)
	}
	return g, nil
}

// SaveGame writes a new state if the stored version still matches
// expectedVersion, returning the new version or ErrConflict.
func (q *Queries) SaveGame(ctx context.Context, s *game.State, expectedVersion int64) (int64, error) {
	body, err := json.Marshal(s)
	if err != nil {
		return 0, err
	}
	status := "active"
	var winner *string
	if s.Phase == game.PhaseFinished {
		status = "finished"
		winner = &s.WinnerID
	}
	var version int64
	err = q.db.QueryRow(ctx,
		`UPDATE games SET state = $3, version = version + 1, status = $4, phase = $5, turn = $6,
		 current_player_id = $7, winner_id = $8, finished_at = $9, updated_at = now()
		 WHERE id = $1 AND version = $2 RETURNING version`,
		s.ID, expectedVersion, body, status, s.Phase, s.Turn, currentPlayerID(s), winner, s.FinishedAt).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrConflict
	}
	if err != nil {
		return 0, err
	}
	return version, q.writeProjections(ctx, s)
}

func currentPlayerID(s *game.State) *string {
	if p := s.CurrentPlayer(); p != nil && s.Phase != game.PhaseFinished {
		return &p.ID
	}
	return nil
}

// writeProjections mirrors the snapshot into the relational tables.
func (q *Queries) writeProjections(ctx context.Context, s *game.State) error {
	b := &pgx.Batch{}
	for _, p := range s.Players {
		var place *int
		if p.Place > 0 {
			place = &p.Place
		}
		b.Queue(`INSERT INTO game_players (game_id, player_id, seat, name, color, status, territories, armies, card_count, place)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			ON CONFLICT (game_id, player_id) DO UPDATE SET status = EXCLUDED.status, territories = EXCLUDED.territories,
			armies = EXCLUDED.armies, card_count = EXCLUDED.card_count, place = EXCLUDED.place`,
			s.ID, p.ID, p.Seat, p.Name, p.Color, p.Status, s.TerritoryCount(p.ID), s.ArmyCount(p.ID), len(p.Cards), place)
	}
	for id, t := range s.Territories {
		b.Queue(`INSERT INTO territories (game_id, territory_id, owner_id, armies) VALUES ($1, $2, $3, $4)
			ON CONFLICT (game_id, territory_id) DO UPDATE SET owner_id = EXCLUDED.owner_id, armies = EXCLUDED.armies
			WHERE territories.owner_id IS DISTINCT FROM EXCLUDED.owner_id OR territories.armies <> EXCLUDED.armies`,
			s.ID, id, t.Owner, t.Armies)
	}
	queueCard := func(c game.Card, location string, holder *string, pos int) {
		var terr *string
		if c.Territory != "" {
			terr = &c.Territory
		}
		b.Queue(`INSERT INTO territory_cards (game_id, card_id, territory_id, symbol, location, holder_id, position)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (game_id, card_id) DO UPDATE SET location = EXCLUDED.location, holder_id = EXCLUDED.holder_id,
			position = EXCLUDED.position`, s.ID, c.ID, terr, c.Symbol, location, holder, pos)
	}
	for i, c := range s.Deck {
		queueCard(c, "deck", nil, i)
	}
	for i, c := range s.Discard {
		queueCard(c, "discard", nil, i)
	}
	for _, p := range s.Players {
		holder := p.ID
		for i, c := range p.Cards {
			queueCard(c, "hand", &holder, i)
		}
	}
	return q.db.SendBatch(ctx, b).Close()
}

// RecordRequest stores an idempotency key, returning ErrDuplicate if it was
// already processed.
func (q *Queries) RecordRequest(ctx context.Context, gameID, playerID, requestID string) error {
	tag, err := q.db.Exec(ctx,
		`INSERT INTO action_requests (game_id, player_id, request_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
		gameID, playerID, requestID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrDuplicate
	}
	return nil
}

// LogEntry is a persisted game event.
type LogEntry struct {
	Seq       int            `json:"seq"`
	Type      string         `json:"type"`
	Actor     string         `json:"actor,omitempty"`
	Message   string         `json:"message"`
	Data      map[string]any `json:"data,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
}

// AppendEvents stores events starting at seq and returns them as log entries.
func (q *Queries) AppendEvents(ctx context.Context, gameID string, seq int, events []game.Event) ([]LogEntry, error) {
	now := time.Now().UTC()
	out := make([]LogEntry, 0, len(events))
	b := &pgx.Batch{}
	for i, e := range events {
		var actor *string
		if e.Actor != "" {
			a := e.Actor
			actor = &a
		}
		data, err := json.Marshal(e.Data)
		if err != nil {
			return nil, err
		}
		b.Queue(`INSERT INTO game_events (game_id, seq, type, actor_id, message, data, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			gameID, seq+i, e.Type, actor, e.Message, data, now)
		out = append(out, LogEntry{Seq: seq + i, Type: e.Type, Actor: e.Actor, Message: e.Message, Data: e.Data, CreatedAt: now})
	}
	return out, q.db.SendBatch(ctx, b).Close()
}

// Events returns log entries with seq > after, oldest first.
func (q *Queries) Events(ctx context.Context, gameID string, after, limit int) ([]LogEntry, error) {
	rows, err := q.db.Query(ctx,
		`SELECT seq, type, COALESCE(actor_id::text, ''), message, data, created_at FROM game_events
		 WHERE game_id = $1 AND seq > $2 ORDER BY seq LIMIT $3`, gameID, after, limit)
	if err != nil {
		return nil, err
	}
	return collectEvents(rows)
}

// RecentEvents returns the last n log entries, oldest first.
func (q *Queries) RecentEvents(ctx context.Context, gameID string, n int) ([]LogEntry, error) {
	rows, err := q.db.Query(ctx,
		`SELECT * FROM (SELECT seq, type, COALESCE(actor_id::text, ''), message, data, created_at FROM game_events
		 WHERE game_id = $1 ORDER BY seq DESC LIMIT $2) t ORDER BY seq`, gameID, n)
	if err != nil {
		return nil, err
	}
	return collectEvents(rows)
}

func collectEvents(rows pgx.Rows) ([]LogEntry, error) {
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (LogEntry, error) {
		var e LogEntry
		var data []byte
		if err := row.Scan(&e.Seq, &e.Type, &e.Actor, &e.Message, &data, &e.CreatedAt); err != nil {
			return e, err
		}
		if len(data) > 0 && string(data) != "null" {
			if err := json.Unmarshal(data, &e.Data); err != nil {
				return e, err
			}
		}
		return e, nil
	})
}

// GameTerritory is a row of the territories projection.
type GameTerritory struct {
	TerritoryID string `json:"territory_id"`
	OwnerID     string `json:"owner_id"`
	Armies      int    `json:"armies"`
}

// Territories reads the territories projection of a game.
func (q *Queries) Territories(ctx context.Context, gameID string) ([]GameTerritory, error) {
	rows, err := q.db.Query(ctx,
		`SELECT territory_id, COALESCE(owner_id::text, ''), armies FROM territories WHERE game_id = $1 ORDER BY territory_id`, gameID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (GameTerritory, error) {
		var t GameTerritory
		err := row.Scan(&t.TerritoryID, &t.OwnerID, &t.Armies)
		return t, err
	})
}
