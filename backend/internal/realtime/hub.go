package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/time/rate"

	"territory-conquest/internal/auth"
	"territory-conquest/internal/game"
	"territory-conquest/internal/lobby"
	"territory-conquest/internal/repository"
)

// Options configures the hub.
type Options struct {
	ReconnectGrace time.Duration
	MaxMessage     int64
	AllowedOrigins []string
	// TickInterval controls how often rooms check for absent players.
	TickInterval time.Duration
	// MessagesPerSecond and MessageBurst rate-limit each connection.
	MessagesPerSecond float64
	MessageBurst      int
}

// Hub owns all loaded rooms.
type Hub struct {
	log      *slog.Logger
	store    *repository.Store
	lobby    *lobby.Service
	engine   *game.Engine
	sessions *auth.Sessions
	opts     Options
	upgrader websocket.Upgrader

	mu     sync.Mutex
	rooms  map[string]*Room
	closed bool
}

// NewHub creates a hub.
func NewHub(log *slog.Logger, store *repository.Store, lob *lobby.Service, engine *game.Engine, sessions *auth.Sessions, opts Options) *Hub {
	if opts.TickInterval == 0 {
		opts.TickInterval = time.Second
	}
	if opts.MaxMessage == 0 {
		opts.MaxMessage = 8192
	}
	if opts.MessagesPerSecond == 0 {
		opts.MessagesPerSecond = 15
	}
	if opts.MessageBurst == 0 {
		opts.MessageBurst = 30
	}
	h := &Hub{log: log, store: store, lobby: lob, engine: engine, sessions: sessions, opts: opts, rooms: map[string]*Room{}}
	h.upgrader = websocket.Upgrader{
		ReadBufferSize:  4096,
		WriteBufferSize: 8192,
		CheckOrigin:     h.checkOrigin,
	}
	return h
}

// checkOrigin accepts same-host origins or explicitly allowed origins.
// Requests without an Origin header (non-browser clients) still need a
// valid session token.
func (h *Hub) checkOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	for _, o := range h.opts.AllowedOrigins {
		if o == "*" || strings.EqualFold(o, origin) {
			return true
		}
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

// ServeWS upgrades an authenticated request to a WebSocket bound to a room.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	player, err := h.sessions.Authenticate(r.Context(), r)
	if err != nil {
		http.Error(w, `{"error":{"code":"unauthorized","message":"no valid session"}}`, http.StatusUnauthorized)
		return
	}
	code, ok := lobby.NormalizeCode(r.URL.Query().Get("room"))
	if !ok {
		http.Error(w, `{"error":{"code":"invalid_room","message":"invalid room code"}}`, http.StatusBadRequest)
		return
	}
	if _, err := h.lobby.View(r.Context(), code); err != nil {
		http.Error(w, `{"error":{"code":"room_not_found","message":"room not found"}}`, http.StatusNotFound)
		return
	}
	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.log.Warn("websocket upgrade failed", "error", err)
		return
	}
	conn.SetReadLimit(h.opts.MaxMessage)

	c := &Client{
		hub:     h,
		conn:    conn,
		player:  player,
		send:    make(chan []byte, 128),
		limiter: rate.NewLimiter(rate.Limit(h.opts.MessagesPerSecond), h.opts.MessageBurst),
		done:    make(chan struct{}),
	}
	room, err := h.acquire(code)
	if err != nil {
		h.log.Error("load room", "room", code, "error", err)
		_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseInternalServerErr, "room unavailable"))
		_ = conn.Close()
		return
	}
	c.room = room
	go c.writePump()
	room.attach(c)
	c.readPump()
	room.detach(c)
	h.release(room)
}

// acquire returns a loaded room, loading it from the database if needed.
func (h *Hub) acquire(code string) (*Room, error) {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil, errors.New("server shutting down")
	}
	r, ok := h.rooms[code]
	if !ok {
		r = newRoom(h, code)
		h.rooms[code] = r
	}
	r.refs++
	h.mu.Unlock()

	r.mu.Lock()
	if !r.loaded {
		if err := r.load(context.Background()); err != nil {
			r.mu.Unlock()
			h.release(r)
			return nil, err
		}
		r.loaded = true
		go r.tickLoop()
	}
	r.mu.Unlock()
	return r, nil
}

func (h *Hub) release(r *Room) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r.refs--
	if r.refs <= 0 {
		delete(h.rooms, r.code)
		r.stopOnce.Do(func() { close(r.stop) })
	}
}

func (h *Hub) loadedRoom(code string) *Room {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.rooms[code]
}

// RoomChanged reloads a room after an out-of-band change (REST join/leave)
// and broadcasts the new room state. Connections of players who left are
// closed.
func (h *Hub) RoomChanged(code string, leftPlayer string) {
	r := h.loadedRoom(code)
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	v, err := h.lobby.View(context.Background(), code)
	if err != nil {
		var le *lobby.Error
		if errors.As(err, &le) && le.Code == "room_not_found" {
			for c := range r.clients {
				c.closeWith(MsgError, "", ErrorPayload{Code: "room_closed", Message: "the room was closed"})
			}
			return
		}
		h.log.Error("reload room", "room", code, "error", err)
		return
	}
	r.view = v
	if leftPlayer != "" && !v.IsMember(leftPlayer) {
		for c := range r.clients {
			if c.player.ID == leftPlayer {
				c.closeWith(MsgError, "", ErrorPayload{Code: "left_room", Message: "you left the room"})
			}
		}
	}
	r.broadcastRoom()
}

// PlayerRenamed updates connected clients and rebroadcasts rooms the
// player belongs to.
func (h *Hub) PlayerRenamed(playerID, name string) {
	h.mu.Lock()
	rooms := make([]*Room, 0, len(h.rooms))
	for _, r := range h.rooms {
		rooms = append(rooms, r)
	}
	h.mu.Unlock()
	for _, r := range rooms {
		r.mu.Lock()
		for c := range r.clients {
			if c.player.ID == playerID {
				c.player.Name = name
			}
		}
		if r.view.IsMember(playerID) {
			if v, err := h.lobby.View(context.Background(), r.code); err == nil {
				r.view = v
				r.broadcastRoom()
			}
		}
		r.mu.Unlock()
	}
}

// Close disconnects every client; used during graceful shutdown.
func (h *Hub) Close() {
	h.mu.Lock()
	h.closed = true
	rooms := make([]*Room, 0, len(h.rooms))
	for _, r := range h.rooms {
		rooms = append(rooms, r)
	}
	h.mu.Unlock()
	for _, r := range rooms {
		r.mu.Lock()
		for c := range r.clients {
			c.closeConn(websocket.CloseGoingAway, "server restarting")
		}
		r.mu.Unlock()
	}
}

func encode(msgType, requestID string, payload any) []byte {
	b, err := json.Marshal(ServerMessage{V: ProtocolVersion, Type: msgType, RequestID: requestID, Payload: payload})
	if err != nil {
		panic(err)
	}
	return b
}
