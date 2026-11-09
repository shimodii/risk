// Package api exposes the REST endpoints and mounts the WebSocket handler.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"territory-conquest/internal/auth"
	"territory-conquest/internal/game"
	"territory-conquest/internal/lobby"
	"territory-conquest/internal/realtime"
	"territory-conquest/internal/repository"
)

// Server holds HTTP dependencies.
type Server struct {
	Log        *slog.Logger
	Store      *repository.Store
	Sessions   *auth.Sessions
	Lobby      *lobby.Service
	Hub        *realtime.Hub
	Map        *game.Map
	TrustProxy bool

	sessionLimiter *RateLimiter
	roomLimiter    *RateLimiter
	joinLimiter    *RateLimiter
}

// Handler builds the HTTP handler with all routes and middleware.
func (s *Server) Handler() http.Handler {
	s.sessionLimiter = NewRateLimiter(6*time.Second, 10)
	s.roomLimiter = NewRateLimiter(10*time.Second, 6)
	s.joinLimiter = NewRateLimiter(2*time.Second, 20)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/map", s.getMap)

	mux.HandleFunc("POST /api/guest/session", s.limit(s.sessionLimiter, s.createSession))
	mux.HandleFunc("GET /api/guest/session", s.authed(s.getSession))
	mux.HandleFunc("PATCH /api/guest/session", s.authed(s.renameSession))

	mux.HandleFunc("POST /api/rooms", s.limit(s.roomLimiter, s.authed(s.createRoom)))
	mux.HandleFunc("GET /api/rooms", s.listRooms)
	mux.HandleFunc("GET /api/rooms/{roomID}", s.getRoom)
	mux.HandleFunc("POST /api/rooms/{roomID}/join", s.limit(s.joinLimiter, s.authed(s.joinRoom)))
	mux.HandleFunc("POST /api/rooms/{roomID}/leave", s.authed(s.leaveRoom))

	mux.HandleFunc("GET /api/games/{gameID}", s.getGame)
	mux.HandleFunc("GET /api/games/{gameID}/history", s.getHistory)

	mux.HandleFunc("GET /ws", s.Hub.ServeWS)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "no such endpoint")
	})
	return s.recoverer(s.logRequests(mux))
}

// ------------------------------------------------------------ middleware ---

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController (and the WebSocket upgrader) reach the
// underlying writer.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ws" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		if r.URL.Path == "/api/health" && sw.status == http.StatusOK {
			return
		}
		s.Log.Info("http request", "method", r.Method, "path", r.URL.Path, "status", sw.status,
			"duration_ms", time.Since(start).Milliseconds(), "ip", clientIP(r, s.TrustProxy))
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				s.Log.Error("panic", "path", r.URL.Path, "panic", v)
				writeError(w, http.StatusInternalServerError, "internal", "internal error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) limit(l *RateLimiter, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !l.Allow(clientIP(r, s.TrustProxy)) {
			w.Header().Set("Retry-After", "5")
			writeError(w, http.StatusTooManyRequests, "rate_limited", "too many requests, slow down")
			return
		}
		next(w, r)
	}
}

func (s *Server) authed(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := s.Sessions.Authenticate(r.Context(), r)
		if errors.Is(err, auth.ErrNoSession) {
			writeError(w, http.StatusUnauthorized, "unauthorized", "create a guest session first")
			return
		}
		if err != nil {
			s.internal(w, r, err)
			return
		}
		next(w, r.WithContext(auth.WithPlayer(r.Context(), p)))
	}
}

// --------------------------------------------------------------- helpers ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": msg}})
}

func (s *Server) internal(w http.ResponseWriter, r *http.Request, err error) {
	s.Log.Error("request failed", "path", r.URL.Path, "error", err)
	writeError(w, http.StatusInternalServerError, "internal", "internal error")
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var le *lobby.Error
	if errors.As(err, &le) {
		writeError(w, le.Status, le.Code, le.Message)
		return
	}
	s.internal(w, r, err)
}

func decodeBody(r *http.Request, dst any) error {
	body := http.MaxBytesReader(nil, r.Body, 16*1024)
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func roomCode(w http.ResponseWriter, r *http.Request) (string, bool) {
	code, ok := lobby.NormalizeCode(r.PathValue("roomID"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_room", "invalid room code")
	}
	return code, ok
}

// -------------------------------------------------------------- handlers ---

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.Store.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "degraded", "database": "unreachable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "database": "ok"})
}

func (s *Server) getMap(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(s.Map.Raw)
}

type sessionResponse struct {
	Player      repository.Player       `json:"player"`
	ActiveRooms []repository.ActiveRoom `json:"active_rooms"`
}

func (s *Server) sessionPayload(ctx context.Context, p repository.Player) (sessionResponse, error) {
	rooms, err := s.Store.Q().ActiveRoomsForPlayer(ctx, p.ID)
	if rooms == nil {
		rooms = []repository.ActiveRoom{}
	}
	return sessionResponse{Player: p, ActiveRooms: rooms}, err
}

// createSession issues a new guest identity, or renames the caller if they
// already hold a valid session (so a browser keeps one identity).
func (s *Server) createSession(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "malformed JSON body")
		return
	}
	name, err := auth.NormalizeName(body.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_name", err.Error())
		return
	}
	if existing, err := s.Sessions.Authenticate(r.Context(), r); err == nil {
		if err := s.Lobby.Rename(r.Context(), existing.ID, name); err != nil {
			s.internal(w, r, err)
			return
		}
		existing.Name = name
		s.Hub.PlayerRenamed(existing.ID, name)
		resp, err := s.sessionPayload(r.Context(), existing)
		if err != nil {
			s.internal(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}
	token, hash, err := auth.NewToken()
	if err != nil {
		s.internal(w, r, err)
		return
	}
	p, err := s.Store.Q().CreatePlayer(r.Context(), uuid.NewString(), name, hash)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	s.Sessions.SetCookie(w, token)
	// The token is also returned for non-browser clients (tests, bots); the
	// web app relies solely on the HTTP-only cookie.
	writeJSON(w, http.StatusCreated, map[string]any{"player": p, "active_rooms": []any{}, "token": token})
}

func (s *Server) getSession(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PlayerFrom(r.Context())
	resp, err := s.sessionPayload(r.Context(), p)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) renameSession(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PlayerFrom(r.Context())
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "malformed JSON body")
		return
	}
	name, err := auth.NormalizeName(body.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_name", err.Error())
		return
	}
	if err := s.Lobby.Rename(r.Context(), p.ID, name); err != nil {
		s.internal(w, r, err)
		return
	}
	p.Name = name
	s.Hub.PlayerRenamed(p.ID, name)
	resp, err := s.sessionPayload(r.Context(), p)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) createRoom(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PlayerFrom(r.Context())
	var opts lobby.Options
	if err := decodeBody(r, &opts); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "malformed JSON body")
		return
	}
	v, err := s.Lobby.CreateRoom(r.Context(), p.ID, opts)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.Log.Info("room created", "room", v.Code, "host", p.ID, "visibility", v.Visibility)
	writeJSON(w, http.StatusCreated, v)
}

func (s *Server) listRooms(w http.ResponseWriter, r *http.Request) {
	rooms, err := s.Store.Q().ListPublicRooms(r.Context(), 20)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if rooms == nil {
		rooms = []repository.PublicRoomSummary{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rooms": rooms})
}

func (s *Server) getRoom(w http.ResponseWriter, r *http.Request) {
	code, ok := roomCode(w, r)
	if !ok {
		return
	}
	v, err := s.Lobby.View(r.Context(), code)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) joinRoom(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PlayerFrom(r.Context())
	code, ok := roomCode(w, r)
	if !ok {
		return
	}
	v, err := s.Lobby.Join(r.Context(), code, p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.Hub.RoomChanged(code, "")
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) leaveRoom(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PlayerFrom(r.Context())
	code, ok := roomCode(w, r)
	if !ok {
		return
	}
	v, err := s.Lobby.Leave(r.Context(), code, p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.Hub.RoomChanged(code, p.ID)
	writeJSON(w, http.StatusOK, map[string]any{"left": true, "room": v})
}

func (s *Server) loadGame(w http.ResponseWriter, r *http.Request) (repository.GameRecord, bool) {
	id, err := uuid.Parse(r.PathValue("gameID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_game", "invalid game id")
		return repository.GameRecord{}, false
	}
	g, err := s.Store.Q().GetGame(r.Context(), id.String())
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusNotFound, "game_not_found", "game not found")
		return g, false
	}
	if err != nil {
		s.internal(w, r, err)
		return g, false
	}
	return g, true
}

// getGame returns the game view; participants see their own cards.
func (s *Server) getGame(w http.ResponseWriter, r *http.Request) {
	g, ok := s.loadGame(w, r)
	if !ok {
		return
	}
	viewer := ""
	if p, err := s.Sessions.Authenticate(r.Context(), r); err == nil && g.State.Player(p.ID) != nil {
		viewer = p.ID
	}
	writeJSON(w, http.StatusOK, realtime.GamePayload{Game: g.State.ViewFor(s.Map, viewer), Version: g.Version})
}

func (s *Server) getHistory(w http.ResponseWriter, r *http.Request) {
	g, ok := s.loadGame(w, r)
	if !ok {
		return
	}
	after, _ := strconv.Atoi(r.URL.Query().Get("after"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	events, err := s.Store.Q().Events(r.Context(), g.ID, max(after, 0), limit)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if events == nil {
		events = []repository.LogEntry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}
