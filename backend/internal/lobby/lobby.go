// Package lobby manages rooms: creation, membership, readiness, colours,
// host settings and starting games. All mutations run in transactions that
// lock the room row, so concurrent joins cannot overfill a room.
package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"

	"territory-conquest/internal/game"
	"territory-conquest/internal/repository"
)

// Colors are the player colour identifiers, in default assignment order.
var Colors = []string{"crimson", "cobalt", "jade", "amber", "violet", "rose"}

// Room statuses.
const (
	StatusLobby    = "lobby"
	StatusInGame   = "in_game"
	StatusFinished = "finished"
)

// Error is a lobby failure with a client-safe code and HTTP status.
type Error struct {
	Code    string
	Message string
	Status  int
}

func (e *Error) Error() string { return e.Message }

func lobbyErr(status int, code, format string, args ...any) error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...), Status: status}
}

// Service implements room operations.
type Service struct {
	Store  *repository.Store
	Engine *game.Engine
	Log    *slog.Logger
}

// RoomView is a room with its members.
type RoomView struct {
	repository.Room
	Players []repository.RoomPlayer `json:"players"`
}

// Options are the host-editable room options.
type Options struct {
	Visibility         *string `json:"visibility"`
	MaxPlayers         *int    `json:"max_players"`
	SetupArmiesPerTurn *int    `json:"setup_armies_per_turn"`
	WildCards          *bool   `json:"wild_cards"`
}

func (o Options) apply(r *repository.Room, members int) error {
	if o.Visibility != nil {
		if *o.Visibility != "public" && *o.Visibility != "private" {
			return lobbyErr(http.StatusBadRequest, "invalid_settings", "visibility must be public or private")
		}
		r.Visibility = *o.Visibility
	}
	if o.MaxPlayers != nil {
		if *o.MaxPlayers < game.MinPlayers || *o.MaxPlayers > game.MaxPlayers {
			return lobbyErr(http.StatusBadRequest, "invalid_settings", "max players must be between %d and %d", game.MinPlayers, game.MaxPlayers)
		}
		if *o.MaxPlayers < members {
			return lobbyErr(http.StatusBadRequest, "invalid_settings", "the room already has %d players", members)
		}
		r.MaxPlayers = *o.MaxPlayers
	}
	if o.SetupArmiesPerTurn != nil {
		if *o.SetupArmiesPerTurn < 1 || *o.SetupArmiesPerTurn > 10 {
			return lobbyErr(http.StatusBadRequest, "invalid_settings", "armies per setup turn must be between 1 and 10")
		}
		r.Settings.SetupArmiesPerTurn = *o.SetupArmiesPerTurn
	}
	if o.WildCards != nil {
		r.Settings.WildCards = *o.WildCards
	}
	return nil
}

const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func newCode() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	return string(b), nil
}

// NormalizeCode upper-cases and validates a room code.
func NormalizeCode(code string) (string, bool) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if len(code) != 6 {
		return "", false
	}
	for _, c := range code {
		if !strings.ContainsRune(codeAlphabet, c) {
			return "", false
		}
	}
	return code, true
}

// CreateRoom creates a room with the caller as host and first member.
func (s *Service) CreateRoom(ctx context.Context, hostID string, opts Options) (RoomView, error) {
	defaults := game.DefaultSettings()
	room := repository.Room{
		HostID:     hostID,
		Visibility: "private",
		MaxPlayers: game.MaxPlayers,
		Settings:   repository.RoomSettings{SetupArmiesPerTurn: defaults.SetupArmiesPerTurn, WildCards: defaults.WildCards},
	}
	if err := opts.apply(&room, 1); err != nil {
		return RoomView{}, err
	}
	for attempt := 0; attempt < 10; attempt++ {
		code, err := newCode()
		if err != nil {
			return RoomView{}, err
		}
		room.Code = code
		err = s.Store.Tx(ctx, func(q *repository.Queries) error {
			created, err := q.CreateRoom(ctx, room)
			if err != nil {
				return err
			}
			room = created
			return q.AddRoomPlayer(ctx, code, hostID, Colors[0], 0)
		})
		if errors.Is(err, repository.ErrDuplicate) {
			continue
		}
		if err != nil {
			return RoomView{}, err
		}
		return s.View(ctx, code)
	}
	return RoomView{}, errors.New("could not allocate a room code")
}

// View loads a room and its members.
func (s *Service) View(ctx context.Context, code string) (RoomView, error) {
	return view(ctx, s.Store.Q(), code)
}

func view(ctx context.Context, q *repository.Queries, code string) (RoomView, error) {
	r, err := q.GetRoom(ctx, code)
	if errors.Is(err, repository.ErrNotFound) {
		return RoomView{}, lobbyErr(http.StatusNotFound, "room_not_found", "room %s does not exist", code)
	}
	if err != nil {
		return RoomView{}, err
	}
	players, err := q.RoomPlayers(ctx, code)
	if err != nil {
		return RoomView{}, err
	}
	if players == nil {
		players = []repository.RoomPlayer{}
	}
	return RoomView{Room: r, Players: players}, nil
}

// IsMember reports whether a player belongs to a room.
func (v RoomView) IsMember(playerID string) bool {
	return slices.ContainsFunc(v.Players, func(p repository.RoomPlayer) bool { return p.PlayerID == playerID })
}

func (s *Service) locked(ctx context.Context, code string, fn func(q *repository.Queries, v RoomView) error) (RoomView, error) {
	var out RoomView
	err := s.Store.Tx(ctx, func(q *repository.Queries) error {
		if _, err := q.LockRoom(ctx, code); err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return lobbyErr(http.StatusNotFound, "room_not_found", "room %s does not exist", code)
			}
			return err
		}
		v, err := view(ctx, q, code)
		if err != nil {
			return err
		}
		if err := fn(q, v); err != nil {
			return err
		}
		out, err = view(ctx, q, code)
		if errors.Is(err, repository.ErrNotFound) || isNotFound(err) {
			out = RoomView{}
			return nil
		}
		return err
	})
	return out, err
}

func isNotFound(err error) bool {
	var le *Error
	return errors.As(err, &le) && le.Code == "room_not_found"
}

// Join adds a player to a lobby. Joining a room you already belong to is a no-op.
func (s *Service) Join(ctx context.Context, code, playerID string) (RoomView, error) {
	return s.locked(ctx, code, func(q *repository.Queries, v RoomView) error {
		if v.IsMember(playerID) {
			return nil
		}
		if v.Status != StatusLobby {
			return lobbyErr(http.StatusConflict, "game_in_progress", "this game has already started")
		}
		if len(v.Players) >= v.MaxPlayers {
			return lobbyErr(http.StatusConflict, "room_full", "this room is full")
		}
		used := map[string]bool{}
		seat := 0
		for _, p := range v.Players {
			used[p.Color] = true
			seat = max(seat, p.Seat+1)
		}
		color := ""
		for _, c := range Colors {
			if !used[c] {
				color = c
				break
			}
		}
		return q.AddRoomPlayer(ctx, code, playerID, color, seat)
	})
}

// Leave removes a player from a lobby or finished room, transferring host
// duties and deleting the room once empty. Leaving a running game keeps the
// membership so the player can return; their turns are auto-played.
func (s *Service) Leave(ctx context.Context, code, playerID string) (RoomView, error) {
	return s.locked(ctx, code, func(q *repository.Queries, v RoomView) error {
		if !v.IsMember(playerID) {
			return lobbyErr(http.StatusNotFound, "not_member", "you are not in this room")
		}
		if v.Status == StatusInGame {
			return nil
		}
		if err := q.RemoveRoomPlayer(ctx, code, playerID); err != nil {
			return err
		}
		var rest []repository.RoomPlayer
		for _, p := range v.Players {
			if p.PlayerID != playerID {
				rest = append(rest, p)
			}
		}
		if len(rest) == 0 {
			return q.DeleteRoom(ctx, code)
		}
		if v.HostID == playerID {
			v.HostID = rest[0].PlayerID
			return q.UpdateRoom(ctx, v.Room)
		}
		return nil
	})
}

// SetReady marks a member ready or not.
func (s *Service) SetReady(ctx context.Context, code, playerID string, ready bool) (RoomView, error) {
	return s.locked(ctx, code, func(q *repository.Queries, v RoomView) error {
		if err := requireLobbyMember(v, playerID); err != nil {
			return err
		}
		return q.SetReady(ctx, code, playerID, ready)
	})
}

// SetColor changes a member's colour if it is free.
func (s *Service) SetColor(ctx context.Context, code, playerID, color string) (RoomView, error) {
	if !slices.Contains(Colors, color) {
		return RoomView{}, lobbyErr(http.StatusBadRequest, "invalid_color", "unknown colour %q", color)
	}
	return s.locked(ctx, code, func(q *repository.Queries, v RoomView) error {
		if err := requireLobbyMember(v, playerID); err != nil {
			return err
		}
		for _, p := range v.Players {
			if p.Color == color && p.PlayerID != playerID {
				return lobbyErr(http.StatusConflict, "color_taken", "that colour is taken")
			}
		}
		err := q.SetColor(ctx, code, playerID, color)
		if errors.Is(err, repository.ErrConflict) {
			return lobbyErr(http.StatusConflict, "color_taken", "that colour is taken")
		}
		return err
	})
}

// UpdateSettings changes host-controlled options.
func (s *Service) UpdateSettings(ctx context.Context, code, playerID string, opts Options) (RoomView, error) {
	return s.locked(ctx, code, func(q *repository.Queries, v RoomView) error {
		if err := requireLobbyMember(v, playerID); err != nil {
			return err
		}
		if v.HostID != playerID {
			return lobbyErr(http.StatusForbidden, "not_host", "only the host can change settings")
		}
		r := v.Room
		if err := opts.apply(&r, len(v.Players)); err != nil {
			return err
		}
		return q.UpdateRoom(ctx, r)
	})
}

func requireLobbyMember(v RoomView, playerID string) error {
	if !v.IsMember(playerID) {
		return lobbyErr(http.StatusForbidden, "not_member", "you are not in this room")
	}
	if v.Status != StatusLobby {
		return lobbyErr(http.StatusConflict, "game_in_progress", "the room is not in the lobby")
	}
	return nil
}

// Started is the result of starting a game.
type Started struct {
	Room   RoomView
	Game   repository.GameRecord
	Events []repository.LogEntry
}

// StartGame creates the game when the host requests it and every other
// member is ready.
func (s *Service) StartGame(ctx context.Context, code, playerID string) (Started, error) {
	var res Started
	room, err := s.locked(ctx, code, func(q *repository.Queries, v RoomView) error {
		if err := requireLobbyMember(v, playerID); err != nil {
			return err
		}
		if v.HostID != playerID {
			return lobbyErr(http.StatusForbidden, "not_host", "only the host can start the game")
		}
		if len(v.Players) < game.MinPlayers {
			return lobbyErr(http.StatusConflict, "not_enough_players", "at least %d players are needed", game.MinPlayers)
		}
		var seeds []game.PlayerSeed
		for _, p := range v.Players {
			if !p.Ready && p.PlayerID != v.HostID {
				return lobbyErr(http.StatusConflict, "players_not_ready", "%s is not ready", p.Name)
			}
			seeds = append(seeds, game.PlayerSeed{ID: p.PlayerID, Name: p.Name, Color: p.Color})
		}
		settings := game.Settings{SetupArmiesPerTurn: v.Settings.SetupArmiesPerTurn, WildCards: v.Settings.WildCards}
		st, events, err := s.Engine.NewGame(uuid.NewString(), seeds, settings)
		if err != nil {
			return err
		}
		if err := q.CreateGame(ctx, code, st); err != nil {
			return err
		}
		entries, err := q.AppendEvents(ctx, st.ID, 1, events)
		if err != nil {
			return err
		}
		r := v.Room
		r.Status = StatusInGame
		r.CurrentGameID = &st.ID
		if err := q.UpdateRoom(ctx, r); err != nil {
			return err
		}
		res.Game = repository.GameRecord{ID: st.ID, RoomCode: code, Status: "active", State: st, Version: 1, NextSeq: 1 + len(entries)}
		res.Events = entries
		return nil
	})
	res.Room = room
	return res, err
}

// Rematch returns a finished room to the lobby.
func (s *Service) Rematch(ctx context.Context, code, playerID string) (RoomView, error) {
	return s.locked(ctx, code, func(q *repository.Queries, v RoomView) error {
		if !v.IsMember(playerID) {
			return lobbyErr(http.StatusForbidden, "not_member", "you are not in this room")
		}
		if v.HostID != playerID {
			return lobbyErr(http.StatusForbidden, "not_host", "only the host can start a new game")
		}
		if v.Status != StatusFinished {
			return lobbyErr(http.StatusConflict, "not_finished", "the current game is not finished")
		}
		r := v.Room
		r.Status = StatusLobby
		r.CurrentGameID = nil
		if err := q.UpdateRoom(ctx, r); err != nil {
			return err
		}
		return q.ResetReady(ctx, code)
	})
}

// MarkFinished flags a room as finished after its game ends.
func MarkFinished(ctx context.Context, q *repository.Queries, code string) error {
	r, err := q.LockRoom(ctx, code)
	if err != nil {
		return err
	}
	r.Status = StatusFinished
	return q.UpdateRoom(ctx, r)
}

// Rename changes a player's display name. In-game names are snapshots and do
// not change.
func (s *Service) Rename(ctx context.Context, playerID, name string) error {
	return s.Store.Q().RenamePlayer(ctx, playerID, name)
}
