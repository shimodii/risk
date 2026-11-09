package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"territory-conquest/internal/auth"
	"territory-conquest/internal/game"
	"territory-conquest/internal/lobby"
	"territory-conquest/internal/repository"
)

// Room is the in-memory actor for one room. Every field is guarded by mu.
type Room struct {
	hub  *Hub
	code string

	refs     int // guarded by hub.mu
	stop     chan struct{}
	stopOnce sync.Once

	mu       sync.Mutex
	loaded   bool
	loadedAt time.Time
	view     lobby.RoomView
	game     *repository.GameRecord
	clients  map[*Client]struct{}
	conns    map[string]int       // player ID -> open connections
	lastSeen map[string]time.Time // player ID -> when their last connection closed
}

func newRoom(h *Hub, code string) *Room {
	return &Room{
		hub:      h,
		code:     code,
		stop:     make(chan struct{}),
		clients:  map[*Client]struct{}{},
		conns:    map[string]int{},
		lastSeen: map[string]time.Time{},
	}
}

// load reads the room and its current game from the database. This is also
// how unfinished games are restored after a server restart.
func (r *Room) load(ctx context.Context) error {
	v, err := r.hub.lobby.View(ctx, r.code)
	if err != nil {
		return err
	}
	r.view = v
	r.loadedAt = time.Now()
	r.game = nil
	if v.CurrentGameID != nil {
		g, err := r.hub.store.Q().GetGame(ctx, *v.CurrentGameID)
		if err != nil {
			return err
		}
		r.game = &g
	}
	return nil
}

func (r *Room) attach(c *Client) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.clients[c] = struct{}{}
	pid := c.player.ID
	r.conns[pid]++
	c.sendMsg(MsgWelcome, "", r.welcome(c))
	if r.conns[pid] == 1 && r.view.IsMember(pid) {
		r.broadcastExcept(c, MsgPresence, map[string]any{"player_id": pid, "name": c.player.Name, "connected": true})
		r.broadcastRoom()
	}
	r.hub.log.Info("client connected", "room", r.code, "player", pid)
}

func (r *Room) detach(c *Client) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.clients[c]; !ok {
		return
	}
	delete(r.clients, c)
	pid := c.player.ID
	r.conns[pid]--
	if r.conns[pid] <= 0 {
		delete(r.conns, pid)
		r.lastSeen[pid] = time.Now()
		if r.view.IsMember(pid) {
			r.broadcast(MsgPresence, map[string]any{"player_id": pid, "name": c.player.Name, "connected": false})
			r.broadcastRoom()
		}
	}
	r.hub.log.Info("client disconnected", "room", r.code, "player", pid)
}

func (r *Room) presence() map[string]PresenceInfo {
	out := map[string]PresenceInfo{}
	now := time.Now()
	for _, p := range r.view.Players {
		if r.conns[p.PlayerID] > 0 {
			out[p.PlayerID] = PresenceInfo{Connected: true}
			continue
		}
		out[p.PlayerID] = PresenceInfo{DisconnectedFor: int(now.Sub(r.absentSince(p.PlayerID)).Seconds())}
	}
	return out
}

// absentSince returns when a member was last connected; members never seen
// since the room was loaded count from the load time.
func (r *Room) absentSince(pid string) time.Time {
	if t, ok := r.lastSeen[pid]; ok {
		return t
	}
	return r.loadedAt
}

func (r *Room) roomPayload() RoomPayload {
	return RoomPayload{RoomView: r.view, Presence: r.presence(), Grace: int(r.hub.opts.ReconnectGrace.Seconds())}
}

func (r *Room) gamePayload(viewer string) *GamePayload {
	if r.game == nil {
		return nil
	}
	return &GamePayload{Game: r.game.State.ViewFor(r.hub.engine.Map, viewer), Version: r.game.Version}
}

func (r *Room) welcome(c *Client) WelcomePayload {
	w := WelcomePayload{
		You:       c.player,
		Spectator: !r.view.IsMember(c.player.ID),
		Room:      r.roomPayload(),
		Game:      r.gamePayload(r.viewerID(c)),
		Log:       []repository.LogEntry{},
	}
	if r.game != nil {
		entries, err := r.hub.store.Q().RecentEvents(context.Background(), r.game.ID, 100)
		if err != nil {
			r.hub.log.Error("load recent events", "game", r.game.ID, "error", err)
		} else if entries != nil {
			w.Log = entries
		}
	}
	return w
}

// viewerID returns the identity used to personalise game views: members see
// their own cards, everyone else gets the spectator view.
func (r *Room) viewerID(c *Client) string {
	if r.view.IsMember(c.player.ID) {
		return c.player.ID
	}
	return ""
}

func (r *Room) broadcast(msgType string, payload any) {
	msg := encode(msgType, "", payload)
	for c := range r.clients {
		c.enqueue(msg)
	}
}

func (r *Room) broadcastExcept(skip *Client, msgType string, payload any) {
	msg := encode(msgType, "", payload)
	for c := range r.clients {
		if c != skip {
			c.enqueue(msg)
		}
	}
}

func (r *Room) broadcastRoom() {
	r.broadcast(MsgRoomState, r.roomPayload())
}

func (r *Room) broadcastGame() {
	for c := range r.clients {
		c.sendMsg(MsgGameState, "", r.gamePayload(r.viewerID(c)))
	}
}

// handle processes one client message. It runs with the room lock held so
// actions on a room are strictly serialised.
func (r *Room) handle(c *Client, m ClientMessage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pid := c.player.ID
	switch m.Type {
	case ActPing:
		c.sendMsg(MsgPong, m.RequestID, map[string]any{"server_time": time.Now().UTC()})
	case ActSync:
		if err := r.load(ctx); err != nil {
			r.fail(c, m.RequestID, err)
			return
		}
		c.sendMsg(MsgWelcome, m.RequestID, r.welcome(c))
	case ActSetReady:
		var p readyPayload
		if r.decode(c, m, &p) {
			r.lobbyOp(c, m.RequestID, func() (lobby.RoomView, error) { return r.hub.lobby.SetReady(ctx, r.code, pid, p.Ready) })
		}
	case ActSetColor:
		var p colorPayload
		if r.decode(c, m, &p) {
			r.lobbyOp(c, m.RequestID, func() (lobby.RoomView, error) { return r.hub.lobby.SetColor(ctx, r.code, pid, p.Color) })
		}
	case ActUpdateSettings:
		var p lobby.Options
		if r.decode(c, m, &p) {
			r.lobbyOp(c, m.RequestID, func() (lobby.RoomView, error) { return r.hub.lobby.UpdateSettings(ctx, r.code, pid, p) })
		}
	case ActSetName:
		var p namePayload
		if !r.decode(c, m, &p) {
			return
		}
		name, err := auth.NormalizeName(p.Name)
		if err != nil {
			c.sendMsg(MsgError, m.RequestID, ErrorPayload{Code: "invalid_name", Message: err.Error()})
			return
		}
		if err := r.hub.lobby.Rename(ctx, pid, name); err != nil {
			r.fail(c, m.RequestID, err)
			return
		}
		for cl := range r.clients {
			if cl.player.ID == pid {
				cl.player.Name = name
			}
		}
		r.lobbyOp(c, m.RequestID, func() (lobby.RoomView, error) { return r.hub.lobby.View(ctx, r.code) })
	case ActStartGame:
		res, err := r.hub.lobby.StartGame(ctx, r.code, pid)
		if err != nil {
			r.fail(c, m.RequestID, err)
			return
		}
		r.view = res.Room
		g := res.Game
		r.game = &g
		r.broadcastRoom()
		r.broadcastGame()
		r.broadcast(MsgLog, map[string]any{"entries": res.Events})
		c.sendMsg(MsgAck, m.RequestID, AckPayload{})
		r.hub.log.Info("game started", "room", r.code, "game", g.ID, "players", len(g.State.Players))
	case ActRematch:
		r.lobbyOp(c, m.RequestID, func() (lobby.RoomView, error) { return r.hub.lobby.Rematch(ctx, r.code, pid) })
		if r.view.CurrentGameID == nil {
			r.game = nil
			r.broadcastGame()
		}
	case ActDeploy:
		var p deployPayload
		if r.decode(c, m, &p) {
			r.gameOp(ctx, c, m, func(e *game.Engine, s *game.State) ([]game.Event, error) {
				return e.Deploy(s, pid, p.Territory, p.Count)
			})
		}
	case ActAttack:
		var p attackPayload
		if r.decode(c, m, &p) {
			r.gameOp(ctx, c, m, func(e *game.Engine, s *game.State) ([]game.Event, error) {
				return e.Attack(s, pid, game.AttackOptions{From: p.From, To: p.To, Dice: p.AttackerDice, Blitz: p.Blitz})
			})
		}
	case ActMoveArmies:
		var p movePayload
		if r.decode(c, m, &p) {
			r.gameOp(ctx, c, m, func(e *game.Engine, s *game.State) ([]game.Event, error) {
				return e.MoveArmies(s, pid, p.Count)
			})
		}
	case ActEndAttack:
		r.gameOp(ctx, c, m, func(e *game.Engine, s *game.State) ([]game.Event, error) { return e.EndAttack(s, pid) })
	case ActFortify:
		var p fortifyPayload
		if r.decode(c, m, &p) {
			r.gameOp(ctx, c, m, func(e *game.Engine, s *game.State) ([]game.Event, error) {
				return e.Fortify(s, pid, p.From, p.To, p.Count)
			})
		}
	case ActEndTurn:
		r.gameOp(ctx, c, m, func(e *game.Engine, s *game.State) ([]game.Event, error) { return e.EndTurn(s, pid) })
	case ActTradeCards:
		var p tradePayload
		if r.decode(c, m, &p) {
			r.gameOp(ctx, c, m, func(e *game.Engine, s *game.State) ([]game.Event, error) {
				return e.TradeCards(s, pid, p.CardIDs)
			})
		}
	default:
		c.sendMsg(MsgError, m.RequestID, ErrorPayload{Code: "unknown_type", Message: "unknown message type"})
	}
}

func (r *Room) decode(c *Client, m ClientMessage, dst any) bool {
	if len(m.Payload) == 0 {
		m.Payload = json.RawMessage("{}")
	}
	if err := json.Unmarshal(m.Payload, dst); err != nil {
		c.sendMsg(MsgError, m.RequestID, ErrorPayload{Code: "invalid_payload", Message: "malformed payload"})
		return false
	}
	return true
}

func (r *Room) fail(c *Client, requestID string, err error) {
	var le *lobby.Error
	var re *game.RuleError
	switch {
	case errors.As(err, &le):
		c.sendMsg(MsgError, requestID, ErrorPayload{Code: le.Code, Message: le.Message})
	case errors.As(err, &re):
		c.sendMsg(MsgError, requestID, ErrorPayload{Code: re.Code, Message: re.Message})
	default:
		r.hub.log.Error("request failed", "room", r.code, "player", c.player.ID, "error", err)
		c.sendMsg(MsgError, requestID, ErrorPayload{Code: "internal", Message: "something went wrong, please retry"})
	}
}

func (r *Room) lobbyOp(c *Client, requestID string, fn func() (lobby.RoomView, error)) {
	v, err := fn()
	if err != nil {
		r.fail(c, requestID, err)
		return
	}
	r.view = v
	r.broadcastRoom()
	c.sendMsg(MsgAck, requestID, AckPayload{})
}

type gameAction func(e *game.Engine, s *game.State) ([]game.Event, error)

// gameOp authenticates, validates, applies, persists and broadcasts one
// game action.
func (r *Room) gameOp(ctx context.Context, c *Client, m ClientMessage, act gameAction) {
	if !r.view.IsMember(c.player.ID) {
		c.sendMsg(MsgError, m.RequestID, ErrorPayload{Code: "spectator", Message: "spectators cannot act"})
		return
	}
	if r.game == nil {
		c.sendMsg(MsgError, m.RequestID, ErrorPayload{Code: "no_game", Message: "no game is running"})
		return
	}
	if m.RequestID == "" || len(m.RequestID) > 64 {
		c.sendMsg(MsgError, m.RequestID, ErrorPayload{Code: "invalid_request_id", Message: "a request_id of at most 64 characters is required"})
		return
	}
	dup, err := r.apply(ctx, c.player.ID, m.RequestID, act)
	if err != nil {
		r.fail(c, m.RequestID, err)
		if errors.Is(err, repository.ErrConflict) {
			c.sendMsg(MsgGameState, "", r.gamePayload(r.viewerID(c)))
		}
		return
	}
	if dup {
		c.sendMsg(MsgGameState, "", r.gamePayload(r.viewerID(c)))
	}
	c.sendMsg(MsgAck, m.RequestID, AckPayload{Duplicate: dup})
}

// apply runs an action against a clone of the state, persists it with an
// optimistic version check and swaps it in only after commit. The request
// ID (if any) is recorded in the same transaction so retries are never
// applied twice.
func (r *Room) apply(ctx context.Context, playerID, requestID string, act gameAction) (duplicate bool, err error) {
	g := r.game
	prevCombat := 0
	if g.State.LastCombat != nil {
		prevCombat = g.State.LastCombat.ID
	}
	next := g.State.Clone()
	events, err := act(r.hub.engine, next)
	if err != nil {
		return false, err
	}
	var version int64
	var entries []repository.LogEntry
	err = r.hub.store.Tx(ctx, func(q *repository.Queries) error {
		if requestID != "" {
			if err := q.RecordRequest(ctx, g.ID, playerID, requestID); err != nil {
				return err
			}
		}
		v, err := q.SaveGame(ctx, next, g.Version)
		if err != nil {
			return err
		}
		version = v
		if entries, err = q.AppendEvents(ctx, g.ID, g.NextSeq, events); err != nil {
			return err
		}
		if next.Phase == game.PhaseFinished && g.State.Phase != game.PhaseFinished {
			return lobby.MarkFinished(ctx, q, r.code)
		}
		return nil
	})
	if errors.Is(err, repository.ErrDuplicate) {
		return true, nil
	}
	if errors.Is(err, repository.ErrConflict) {
		// Another writer changed the game; reload the authoritative state.
		if lerr := r.load(ctx); lerr != nil {
			r.hub.log.Error("reload after conflict", "room", r.code, "error", lerr)
		}
		return false, err
	}
	if err != nil {
		return false, err
	}

	g.State = next
	g.Version = version
	g.NextSeq += len(entries)
	if next.LastCombat != nil && next.LastCombat.ID != prevCombat {
		r.broadcast(MsgCombat, next.LastCombat)
	}
	r.broadcastGame()
	r.broadcast(MsgLog, map[string]any{"entries": entries})
	if next.Phase == game.PhaseFinished {
		if v, err := r.hub.lobby.View(ctx, r.code); err == nil {
			r.view = v
		}
		r.broadcastRoom()
		r.hub.log.Info("game finished", "room", r.code, "game", g.ID, "winner", next.WinnerID)
	}
	return false, nil
}

func (r *Room) tickLoop() {
	t := time.NewTicker(r.hub.opts.TickInterval)
	defer t.Stop()
	for {
		select {
		case <-r.stop:
			return
		case <-t.C:
			r.tick()
		}
	}
}

// tick auto-plays the current turn when its player has been away for longer
// than the reconnection grace period. Absent players are never eliminated
// for being disconnected.
func (r *Room) tick() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.game == nil || r.game.State.Phase == game.PhaseFinished {
		return
	}
	cp := r.game.State.CurrentPlayer()
	if cp == nil || r.conns[cp.ID] > 0 {
		return
	}
	if time.Since(r.absentSince(cp.ID)) < r.hub.opts.ReconnectGrace {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := r.apply(ctx, cp.ID, "", func(e *game.Engine, s *game.State) ([]game.Event, error) {
		return e.AutoPlay(s)
	}); err != nil {
		r.hub.log.Error("auto play failed", "room", r.code, "player", cp.ID, "error", err)
	}
}
