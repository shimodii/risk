// Package integration runs the full backend (HTTP, WebSockets, PostgreSQL)
// in-process. Set TEST_DATABASE_URL to run it, e.g.
//
//	TEST_DATABASE_URL=postgres://test:test@localhost:55432/tc_test?sslmode=disable go test ./internal/integration
package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5/pgxpool"

	"territory-conquest/internal/api"
	"territory-conquest/internal/auth"
	"territory-conquest/internal/database"
	"territory-conquest/internal/game"
	"territory-conquest/internal/lobby"
	"territory-conquest/internal/realtime"
	"territory-conquest/internal/repository"
	"territory-conquest/migrations"
)

var (
	pool     *pgxpool.Pool
	worldMap = game.MustDefaultMap()
)

func TestMain(m *testing.M) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		fmt.Println("TEST_DATABASE_URL not set; skipping integration tests")
		os.Exit(0)
	}
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	var err error
	pool, err = database.Connect(ctx, url, 30*time.Second, log)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	if err := database.Migrate(ctx, pool, migrations.FS, log); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	// Migrations must be idempotent.
	if err := database.Migrate(ctx, pool, migrations.FS, log); err != nil {
		fmt.Println("second migrate:", err)
		os.Exit(1)
	}
	code := m.Run()
	pool.Close()
	os.Exit(code)
}

// ---------------------------------------------------------------- harness ---

type server struct {
	t     *testing.T
	ts    *httptest.Server
	hub   *realtime.Hub
	store *repository.Store
}

func startServer(t *testing.T, grace time.Duration) *server {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if os.Getenv("TEST_VERBOSE") != "" {
		log = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	store := repository.New(pool)
	engine := game.NewEngine(worldMap)
	sessions := &auth.Sessions{Store: store, TTL: time.Hour}
	lob := &lobby.Service{Store: store, Engine: engine, Log: log}
	hub := realtime.NewHub(log, store, lob, engine, sessions, realtime.Options{ReconnectGrace: grace, TickInterval: 50 * time.Millisecond, MessagesPerSecond: 10000, MessageBurst: 10000})
	srv := &api.Server{Log: log, Store: store, Sessions: sessions, Lobby: lob, Hub: hub, Map: worldMap}
	ts := httptest.NewServer(srv.Handler())
	s := &server{t: t, ts: ts, hub: hub, store: store}
	t.Cleanup(s.stop)
	return s
}

func (s *server) stop() {
	s.hub.Close()
	s.ts.Close()
}

type player struct {
	srv   *server
	ID    string
	Name  string
	token string
}

func (s *server) do(method, path, token string, body any) (int, map[string]any) {
	s.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, s.ts.URL+path, rd)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func (s *server) guest(name string) *player {
	s.t.Helper()
	code, body := s.do("POST", "/api/guest/session", "", map[string]string{"name": name})
	if code != http.StatusCreated {
		s.t.Fatalf("create session: %d %v", code, body)
	}
	p := body["player"].(map[string]any)
	return &player{srv: s, ID: p["id"].(string), Name: name, token: body["token"].(string)}
}

func (p *player) withServer(s *server) *player {
	return &player{srv: s, ID: p.ID, Name: p.Name, token: p.token}
}

func (p *player) createRoom(opts map[string]any) string {
	p.srv.t.Helper()
	code, body := p.srv.do("POST", "/api/rooms", p.token, opts)
	if code != http.StatusCreated {
		p.srv.t.Fatalf("create room: %d %v", code, body)
	}
	return body["code"].(string)
}

func (p *player) join(room string) {
	p.srv.t.Helper()
	code, body := p.srv.do("POST", "/api/rooms/"+room+"/join", p.token, nil)
	if code != http.StatusOK {
		p.srv.t.Fatalf("join room: %d %v", code, body)
	}
}

type msg struct {
	Type      string          `json:"type"`
	RequestID string          `json:"request_id"`
	Payload   json.RawMessage `json:"payload"`
}

type conn struct {
	t    *testing.T
	p    *player
	ws   *websocket.Conn
	msgs chan msg
	wmu  sync.Mutex

	mu      sync.Mutex
	state   *game.View
	combat  *game.CombatResult
	waiters map[string]chan msg
}

var reqCounter atomic.Int64

func (p *player) connect(room string) *conn {
	p.srv.t.Helper()
	url := "ws" + strings.TrimPrefix(p.srv.ts.URL, "http") + "/ws?room=" + room
	h := http.Header{}
	h.Set("Authorization", "Bearer "+p.token)
	ws, resp, err := websocket.DefaultDialer.Dial(url, h)
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		p.srv.t.Fatalf("dial: %v (status %d)", err, status)
	}
	c := &conn{t: p.srv.t, p: p, ws: ws, msgs: make(chan msg, 4096), waiters: map[string]chan msg{}}
	go c.readLoop()
	p.srv.t.Cleanup(func() { _ = ws.Close() })
	c.expect("welcome", nil)
	return c
}

func (c *conn) readLoop() {
	defer close(c.msgs)
	for {
		_, data, err := c.ws.ReadMessage()
		if err != nil {
			return
		}
		var m msg
		if err := json.Unmarshal(data, &m); err != nil {
			continue
		}
		switch m.Type {
		case "ack", "error", "pong":
			c.mu.Lock()
			w, ok := c.waiters[m.RequestID]
			delete(c.waiters, m.RequestID)
			c.mu.Unlock()
			if ok {
				w <- m
				continue
			}
		case "combat_result":
			var cr game.CombatResult
			if json.Unmarshal(m.Payload, &cr) == nil {
				c.mu.Lock()
				c.combat = &cr
				c.mu.Unlock()
			}
		case "game_state":
			var gp struct {
				Game *game.View `json:"game"`
			}
			if json.Unmarshal(m.Payload, &gp) == nil && gp.Game != nil {
				c.mu.Lock()
				c.state = gp.Game
				c.mu.Unlock()
			}
		case "welcome":
			var w struct {
				Game *struct {
					Game *game.View `json:"game"`
				} `json:"game"`
			}
			if json.Unmarshal(m.Payload, &w) == nil && w.Game != nil {
				c.mu.Lock()
				c.state = w.Game.Game
				c.mu.Unlock()
			}
		}
		// Never block the reader: tests that do not consume notifications
		// would otherwise stall reply routing once the buffer fills.
		select {
		case c.msgs <- m:
		default:
		}
	}
}

func (c *conn) close() { _ = c.ws.Close() }

func (c *conn) view() *game.View {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

func (c *conn) send(typ string, payload any) string {
	id := fmt.Sprintf("%s-%d", c.p.Name, reqCounter.Add(1))
	c.sendWithID(id, typ, payload)
	return id
}

func (c *conn) lastCombat() *game.CombatResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.combat
}

// waitCombat waits for a combat result newer than prev.
func (c *conn) waitCombat(prev int) *game.CombatResult {
	c.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cr := c.lastCombat(); cr != nil && cr.ID > prev {
			return cr
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.t.Fatalf("%s: no combat result received", c.p.Name)
	return nil
}

func (c *conn) sendWithID(id, typ string, payload any) {
	c.mu.Lock()
	c.waiters[id] = make(chan msg, 1)
	c.mu.Unlock()
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if err := c.ws.WriteJSON(map[string]any{"v": 1, "type": typ, "request_id": id, "payload": payload}); err != nil {
		c.t.Fatalf("write: %v", err)
	}
}

// expect waits for a message of the given type matching pred.
func (c *conn) expect(typ string, pred func(msg) bool) msg {
	c.t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case m, ok := <-c.msgs:
			if !ok {
				c.t.Fatalf("%s: connection closed while waiting for %s", c.p.Name, typ)
			}
			if m.Type == typ && (pred == nil || pred(m)) {
				return m
			}
		case <-timeout:
			c.t.Fatalf("%s: timed out waiting for %s", c.p.Name, typ)
		}
	}
}

// call sends a request and waits for its ack or error.
func (c *conn) call(typ string, payload any) msg {
	c.t.Helper()
	id := c.send(typ, payload)
	return c.reply(id)
}

func (c *conn) reply(id string) msg {
	c.t.Helper()
	c.mu.Lock()
	w, ok := c.waiters[id]
	c.mu.Unlock()
	if !ok {
		c.t.Fatalf("no pending request %s", id)
	}
	select {
	case m := <-w:
		return m
	case <-time.After(5 * time.Second):
		c.t.Fatalf("timed out waiting for reply to %s", id)
	}
	return msg{}
}

func (c *conn) mustOK(typ string, payload any) {
	c.t.Helper()
	m := c.call(typ, payload)
	if m.Type != "ack" {
		c.t.Fatalf("%s %s rejected: %s", c.p.Name, typ, m.Payload)
	}
}

func errCode(m msg) string {
	var e struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(m.Payload, &e)
	return e.Code
}

// waitState waits until the connection's latest view satisfies pred.
func (c *conn) waitState(pred func(v *game.View) bool) *game.View {
	c.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if v := c.view(); v != nil && pred(v) {
			return v
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.t.Fatalf("%s: state condition not reached; last view %+v", c.p.Name, c.view())
	return nil
}

func ownedBy(v *game.View, pid string) []string {
	var out []string
	for _, id := range worldMap.IDs() {
		if v.Territories[id].Owner == pid {
			out = append(out, id)
		}
	}
	return out
}

// startTwoPlayerGame creates a room, joins, readies and starts a game.
func startTwoPlayerGame(t *testing.T, s *server) (room string, a, b *player, ca, cb *conn) {
	a = s.guest("Alice")
	b = s.guest("Bob")
	room = a.createRoom(map[string]any{"visibility": "private", "setup_armies_per_turn": 10})
	b.join(room)
	ca = a.connect(room)
	cb = b.connect(room)
	cb.mustOK("set_ready", map[string]bool{"ready": true})
	ca.mustOK("start_game", nil)
	ca.waitState(func(v *game.View) bool { return v.Phase == game.PhaseSetup })
	cb.waitState(func(v *game.View) bool { return v.Phase == game.PhaseSetup })
	return
}

func connFor(v *game.View, conns ...*conn) *conn {
	for _, c := range conns {
		if c.p.ID == v.CurrentPlayerID {
			return c
		}
	}
	return nil
}

// finishSetup places all starting armies through the WebSocket API.
func finishSetup(t *testing.T, ca, cb *conn) {
	for i := 0; i < 100; i++ {
		v := ca.waitState(func(*game.View) bool { return true })
		if v.Phase != game.PhaseSetup {
			return
		}
		cur := connFor(v, ca, cb)
		cur.waitState(func(cv *game.View) bool { return cv.CurrentPlayerID == cur.p.ID && cv.Phase == game.PhaseSetup })
		cv := cur.view()
		quota := cv.SetupQuota - cv.SetupPlaced
		terr := ownedBy(cv, cur.p.ID)[0]
		before := cv.SetupPlaced
		cur.mustOK("deploy_armies", map[string]any{"territory": terr, "count": quota})
		ca.waitState(func(nv *game.View) bool {
			return nv.CurrentPlayerID != cur.p.ID || nv.Phase != game.PhaseSetup || nv.SetupPlaced != before
		})
	}
	t.Fatal("setup did not finish")
}

// ------------------------------------------------------------------ tests ---

func TestHealthAndMap(t *testing.T) {
	s := startServer(t, time.Minute)
	code, body := s.do("GET", "/api/health", "", nil)
	if code != 200 || body["database"] != "ok" {
		t.Fatalf("health: %d %v", code, body)
	}
	code, body = s.do("GET", "/api/map", "", nil)
	if code != 200 || len(body["territories"].([]any)) != 42 {
		t.Fatalf("map: %d", code)
	}
}

func TestGuestSessions(t *testing.T) {
	s := startServer(t, time.Minute)
	code, _ := s.do("GET", "/api/guest/session", "", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without session, got %d", code)
	}
	code, body := s.do("POST", "/api/guest/session", "", map[string]string{"name": "  "})
	if code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty name, got %d %v", code, body)
	}
	p := s.guest("Zed")
	code, body = s.do("GET", "/api/guest/session", p.token, nil)
	if code != 200 || body["player"].(map[string]any)["id"] != p.ID {
		t.Fatalf("session lookup: %d %v", code, body)
	}
	code, _ = s.do("GET", "/api/guest/session", "forged-token", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("forged token accepted: %d", code)
	}
	code, body = s.do("PATCH", "/api/guest/session", p.token, map[string]string{"name": "Zara"})
	if code != 200 || body["player"].(map[string]any)["name"] != "Zara" {
		t.Fatalf("rename: %d %v", code, body)
	}
}

func TestRoomCreationJoinAndLeave(t *testing.T) {
	s := startServer(t, time.Minute)
	host := s.guest("Host")
	room := host.createRoom(map[string]any{"visibility": "public", "max_players": 3})

	code, body := s.do("GET", "/api/rooms/"+room, "", nil)
	if code != 200 || body["status"] != "lobby" || len(body["players"].([]any)) != 1 {
		t.Fatalf("get room: %d %v", code, body)
	}
	code, body = s.do("GET", "/api/rooms", "", nil)
	found := false
	for _, r := range body["rooms"].([]any) {
		if r.(map[string]any)["code"] == room {
			found = true
		}
	}
	if code != 200 || !found {
		t.Fatalf("public room missing from list: %v", body)
	}

	p2, p3, p4 := s.guest("Two"), s.guest("Three"), s.guest("Four")
	p2.join(room)
	p2.join(room) // idempotent
	p3.join(room)
	code, body = s.do("POST", "/api/rooms/"+room+"/join", p4.token, nil)
	if code != http.StatusConflict || body["error"].(map[string]any)["code"] != "room_full" {
		t.Fatalf("expected room_full, got %d %v", code, body)
	}
	_, body = s.do("GET", "/api/rooms/"+room, "", nil)
	colors := map[string]bool{}
	for _, p := range body["players"].([]any) {
		colors[p.(map[string]any)["color"].(string)] = true
	}
	if len(colors) != 3 {
		t.Fatalf("players should get distinct colours: %v", colors)
	}

	// Host leaves: host duty transfers.
	code, _ = s.do("POST", "/api/rooms/"+room+"/leave", host.token, nil)
	if code != 200 {
		t.Fatalf("leave: %d", code)
	}
	_, body = s.do("GET", "/api/rooms/"+room, "", nil)
	if body["host_id"] != p2.ID {
		t.Fatalf("host not transferred: %v", body["host_id"])
	}
	code, _ = s.do("GET", "/api/rooms/NQPEZZ", "", nil)
	if code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", code)
	}
	code, _ = s.do("POST", "/api/rooms", "", map[string]any{})
	if code != http.StatusUnauthorized {
		t.Fatalf("room creation without session should be 401, got %d", code)
	}
}

func TestConcurrentJoinsNeverOverfill(t *testing.T) {
	s := startServer(t, time.Minute)
	host := s.guest("Host")
	room := host.createRoom(map[string]any{"max_players": 4})
	var players []*player
	for i := 0; i < 8; i++ {
		players = append(players, s.guest(fmt.Sprintf("P%d", i)))
	}
	var wg sync.WaitGroup
	for _, p := range players {
		wg.Add(1)
		go func(p *player) {
			defer wg.Done()
			s.do("POST", "/api/rooms/"+room+"/join", p.token, nil)
		}(p)
	}
	wg.Wait()
	_, body := s.do("GET", "/api/rooms/"+room, "", nil)
	if n := len(body["players"].([]any)); n != 4 {
		t.Fatalf("room has %d players, want 4", n)
	}
}

func TestLobbyOverWebSocket(t *testing.T) {
	s := startServer(t, time.Minute)
	a, b := s.guest("Alice"), s.guest("Bob")
	room := a.createRoom(nil)
	ca := a.connect(room)
	b.join(room)
	ca.expect("room_state", func(m msg) bool { return strings.Contains(string(m.Payload), b.ID) })
	cb := b.connect(room)

	// Start blocked until Bob is ready; Bob cannot start (not host).
	if m := ca.call("start_game", nil); errCode(m) != "players_not_ready" {
		t.Fatalf("expected players_not_ready, got %s", m.Payload)
	}
	if m := cb.call("start_game", nil); errCode(m) != "not_host" {
		t.Fatalf("expected not_host, got %s", m.Payload)
	}
	if m := cb.call("set_color", map[string]string{"color": "crimson"}); errCode(m) != "color_taken" {
		t.Fatalf("expected color_taken, got %s", m.Payload)
	}
	cb.mustOK("set_color", map[string]string{"color": "violet"})
	if m := cb.call("update_settings", map[string]any{"max_players": 3}); errCode(m) != "not_host" {
		t.Fatalf("expected not_host for settings, got %s", m.Payload)
	}
	ca.mustOK("update_settings", map[string]any{"max_players": 3, "wild_cards": false})
	cb.mustOK("set_name", map[string]string{"name": "Bobby"})
	ca.expect("room_state", func(m msg) bool { return strings.Contains(string(m.Payload), "Bobby") })
	cb.mustOK("set_ready", map[string]bool{"ready": true})
	ca.expect("room_state", func(m msg) bool { return strings.Contains(string(m.Payload), `"ready":true`) })
	ca.mustOK("start_game", nil)
	v := cb.waitState(func(v *game.View) bool { return v.Phase == game.PhaseSetup })
	if v.Settings.WildCards {
		t.Fatal("settings not applied to game")
	}
	for _, p := range v.Players {
		if p.ID == b.ID && (p.Name != "Bobby" || p.Color != "violet") {
			t.Fatalf("player snapshot wrong: %+v", p)
		}
	}
	// Nobody can join a running game.
	c := s.guest("Late")
	code, body := s.do("POST", "/api/rooms/"+room+"/join", c.token, nil)
	if code != http.StatusConflict {
		t.Fatalf("late join should fail: %d %v", code, body)
	}
}

func TestFullTurnIsConsistentAcrossClients(t *testing.T) {
	s := startServer(t, time.Minute)
	_, _, _, ca, cb := startTwoPlayerGame(t, s)

	// Non-current player is rejected.
	v := ca.view()
	other := ca
	if v.CurrentPlayerID == ca.p.ID {
		other = cb
	}
	terr := ownedBy(v, other.p.ID)[0]
	if m := other.call("deploy_armies", map[string]any{"territory": terr, "count": 1}); errCode(m) != game.CodeNotYourTurn {
		t.Fatalf("expected not_your_turn, got %s", m.Payload)
	}

	finishSetup(t, ca, cb)
	v = ca.waitState(func(v *game.View) bool { return v.Phase == game.PhaseReinforce })
	cur := connFor(v, ca, cb)
	opp := ca
	if cur == ca {
		opp = cb
	}
	cv := cur.waitState(func(v *game.View) bool { return v.Phase == game.PhaseReinforce })

	// Find a border territory to reinforce and attack from.
	var from, to string
	for _, id := range ownedBy(cv, cur.p.ID) {
		td, _ := worldMap.Territory(id)
		for _, nb := range td.Adjacent {
			if cv.Territories[nb].Owner == opp.p.ID {
				from, to = id, nb
				break
			}
		}
		if from != "" {
			break
		}
	}
	reinf := cv.Reinforcements
	before := cv.Territories[from].Armies
	cur.mustOK("deploy_armies", map[string]any{"territory": from, "count": reinf})
	cv = cur.waitState(func(v *game.View) bool { return v.Phase == game.PhaseAttack })
	if cv.Territories[from].Armies != before+reinf {
		t.Fatalf("deploy not applied: %d -> %d", before, cv.Territories[from].Armies)
	}

	// Attack once; both clients receive the same combat result.
	dice := min(3, cv.Territories[from].Armies-1)
	cur.mustOK("attack", map[string]any{"from_territory": from, "to_territory": to, "attacker_dice": dice})
	r1, _ := json.Marshal(cur.waitCombat(0))
	r2, _ := json.Marshal(opp.waitCombat(0))
	if string(r1) != string(r2) {
		t.Fatalf("combat results differ:\n%s\n%s", r1, r2)
	}
	var res game.CombatResult
	_ = json.Unmarshal(r1, &res)
	if len(res.AttackerDice) != dice || res.AttackerLosses+res.DefenderLosses != min(dice, len(res.DefenderDice)) {
		t.Fatalf("bad combat result %+v", res)
	}
	for _, d := range append(res.AttackerDice, res.DefenderDice...) {
		if d < 1 || d > 6 {
			t.Fatalf("invalid die %d", d)
		}
	}
	cv = cur.waitState(func(v *game.View) bool { return v.LastCombat != nil && v.LastCombat.ID == res.ID })
	if cv.PendingMove != nil {
		cur.mustOK("move_armies", map[string]any{"count": cv.PendingMove.Min})
	}
	cur.mustOK("end_attack", nil)
	cur.mustOK("end_turn", nil)

	final := cur.waitState(func(v *game.View) bool { return v.CurrentPlayerID == opp.p.ID && v.Phase == game.PhaseReinforce })
	ov := opp.waitState(func(v *game.View) bool { return v.Turn == final.Turn && v.CurrentPlayerID == opp.p.ID })
	a, _ := json.Marshal(final.Territories)
	b, _ := json.Marshal(ov.Territories)
	if string(a) != string(b) {
		t.Fatal("clients disagree on territory state")
	}
	// Server-side history contains the actions.
	code, body := s.do("GET", "/api/games/"+final.ID+"/history", "", nil)
	if code != 200 || len(body["events"].([]any)) < 5 {
		t.Fatalf("history: %d %v", code, body)
	}
}

func TestDuplicateRequestIsAppliedOnce(t *testing.T) {
	s := startServer(t, time.Minute)
	_, _, _, ca, cb := startTwoPlayerGame(t, s)
	v := ca.view()
	cur := connFor(v, ca, cb)
	cv := cur.view()
	terr := ownedBy(cv, cur.p.ID)[0]
	before := cv.Territories[terr].Armies
	cur.sendWithID("dup-1", "deploy_armies", map[string]any{"territory": terr, "count": 1})
	if m := cur.reply("dup-1"); m.Type != "ack" {
		t.Fatalf("first request failed: %s", m.Payload)
	}
	cur.sendWithID("dup-1", "deploy_armies", map[string]any{"territory": terr, "count": 1})
	m := cur.reply("dup-1")
	if m.Type != "ack" || !strings.Contains(string(m.Payload), "duplicate") {
		t.Fatalf("expected duplicate ack, got %s %s", m.Type, m.Payload)
	}
	time.Sleep(100 * time.Millisecond)
	if got := cur.view().Territories[terr].Armies; got != before+1 {
		t.Fatalf("duplicate request applied twice: %d -> %d", before, got)
	}
}

func TestConcurrentActionsKeepStateConsistent(t *testing.T) {
	s := startServer(t, time.Minute)
	_, _, _, ca, cb := startTwoPlayerGame(t, s)
	finishSetup(t, ca, cb)
	v := ca.waitState(func(v *game.View) bool { return v.Phase == game.PhaseReinforce })
	cur := connFor(v, ca, cb)
	cv := cur.waitState(func(v *game.View) bool { return v.Phase == game.PhaseReinforce })
	reinf := cv.Reinforcements
	total := 0
	for _, p := range cv.Players {
		if p.ID == cur.p.ID {
			total = p.Armies
		}
	}
	// A second connection of the same player races the first one; together
	// they request more armies than are available.
	cur2 := cur.p.connect(func() string {
		code, body := s.do("GET", "/api/guest/session", cur.p.token, nil)
		_ = code
		return body["active_rooms"].([]any)[0].(map[string]any)["code"].(string)
	}())
	terrs := ownedBy(cv, cur.p.ID)
	var wg sync.WaitGroup
	var acks atomic.Int64
	for i := 0; i < reinf+4; i++ {
		c := cur
		if i%2 == 1 {
			c = cur2
		}
		wg.Add(1)
		go func(c *conn, terr string) {
			defer wg.Done()
			if m := c.call("deploy_armies", map[string]any{"territory": terr, "count": 1}); m.Type == "ack" {
				acks.Add(1)
			}
		}(c, terrs[i%len(terrs)])
	}
	wg.Wait()
	if int(acks.Load()) != reinf {
		t.Fatalf("%d deploys accepted, want exactly %d", acks.Load(), reinf)
	}
	fv := ca.waitState(func(v *game.View) bool { return v.Phase == game.PhaseAttack })
	for _, p := range fv.Players {
		if p.ID == cur.p.ID && p.Armies != total+reinf {
			t.Fatalf("army total %d, want %d", p.Armies, total+reinf)
		}
	}
	// The database projection agrees with the snapshot.
	rows, err := s.store.Q().Territories(context.Background(), fv.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if fv.Territories[r.TerritoryID].Armies != r.Armies || fv.Territories[r.TerritoryID].Owner != r.OwnerID {
			t.Fatalf("projection mismatch for %s", r.TerritoryID)
		}
	}
}

func TestReconnectionRestoresIdentityAndState(t *testing.T) {
	s := startServer(t, time.Minute)
	room, _, b, ca, cb := startTwoPlayerGame(t, s)
	cb.close()
	ca.expect("presence", func(m msg) bool {
		return strings.Contains(string(m.Payload), b.ID) && strings.Contains(string(m.Payload), `"connected":false`)
	})
	// Game continues to exist; Bob is not eliminated.
	cb2 := b.connect(room)
	ca.expect("presence", func(m msg) bool { return strings.Contains(string(m.Payload), `"connected":true`) })
	v := cb2.view()
	if v == nil || v.Phase != game.PhaseSetup {
		t.Fatal("reconnected client did not receive game state")
	}
	for _, p := range v.Players {
		if p.Status != game.StatusActive {
			t.Fatal("disconnect must not eliminate a player")
		}
	}
	if len(v.MyCards) != 0 || ownedBy(v, b.ID) == nil {
		t.Fatal("reconnected player lost their identity")
	}
}

func TestSpectatorCannotAct(t *testing.T) {
	s := startServer(t, time.Minute)
	room, _, _, ca, _ := startTwoPlayerGame(t, s)
	spec := s.guest("Watcher")
	cs := spec.connect(room)
	v := cs.view()
	if v == nil {
		t.Fatal("spectator should see the game")
	}
	terr := ownedBy(ca.view(), ca.view().CurrentPlayerID)[0]
	if m := cs.call("deploy_armies", map[string]any{"territory": terr, "count": 1}); errCode(m) != "spectator" {
		t.Fatalf("spectator action accepted: %s", m.Payload)
	}
}

func TestGameSurvivesServerRestart(t *testing.T) {
	s1 := startServer(t, time.Minute)
	room, a, b, ca, cb := startTwoPlayerGame(t, s1)
	cur := connFor(ca.view(), ca, cb)
	terr := ownedBy(cur.view(), cur.p.ID)[0]
	cur.mustOK("deploy_armies", map[string]any{"territory": terr, "count": 1})
	snapshot := cur.waitState(func(v *game.View) bool { return v.SetupPlaced == 1 })
	s1.stop()

	s2 := startServer(t, time.Minute)
	c2 := a.withServer(s2).connect(room)
	v := c2.view()
	if v == nil {
		t.Fatal("game not restored")
	}
	x, _ := json.Marshal(snapshot.Territories)
	y, _ := json.Marshal(v.Territories)
	if string(x) != string(y) || v.CurrentPlayerID != snapshot.CurrentPlayerID || v.SetupPlaced != 1 {
		t.Fatal("restored state differs from the state before restart")
	}
	// Play continues on the new server.
	b2 := b.withServer(s2).connect(room)
	cur2 := connFor(v, c2, b2)
	cur2.mustOK("deploy_armies", map[string]any{"territory": terr, "count": 1})
}

func TestStaleVersionIsRejected(t *testing.T) {
	s := startServer(t, time.Minute)
	_, _, _, ca, _ := startTwoPlayerGame(t, s)
	ctx := context.Background()
	g, err := s.store.Q().GetGame(ctx, ca.view().ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.Q().SaveGame(ctx, g.State, g.Version-1); err != repository.ErrConflict {
		t.Fatalf("expected conflict for stale version, got %v", err)
	}
}

func TestAbsentPlayerTurnIsAutoPlayed(t *testing.T) {
	s := startServer(t, 300*time.Millisecond)
	_, _, _, ca, cb := startTwoPlayerGame(t, s)
	v := ca.view()
	cur := connFor(v, ca, cb)
	other := ca
	if cur == ca {
		other = cb
	}
	cur.close()
	nv := other.waitState(func(nv *game.View) bool { return nv.CurrentPlayerID == other.p.ID })
	for _, p := range nv.Players {
		if p.Status != game.StatusActive {
			t.Fatal("absent player must not be eliminated")
		}
	}
	other.expect("log", func(m msg) bool { return strings.Contains(string(m.Payload), "auto_turn") })
}

func TestWebSocketRateLimit(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := repository.New(pool)
	engine := game.NewEngine(worldMap)
	sessions := &auth.Sessions{Store: store, TTL: time.Hour}
	lob := &lobby.Service{Store: store, Engine: engine, Log: log}
	hub := realtime.NewHub(log, store, lob, engine, sessions, realtime.Options{ReconnectGrace: time.Minute, MessagesPerSecond: 1, MessageBurst: 3})
	srv := &api.Server{Log: log, Store: store, Sessions: sessions, Lobby: lob, Hub: hub, Map: worldMap}
	ts := httptest.NewServer(srv.Handler())
	limited := &server{t: t, ts: ts, hub: hub, store: store}
	t.Cleanup(limited.stop)
	p := limited.guest("Spammer")
	c := p.connect(p.createRoom(nil))
	limitedCount := 0
	for i := 0; i < 8; i++ {
		if m := c.call("ping", nil); errCode(m) == "rate_limited" {
			limitedCount++
		}
	}
	if limitedCount == 0 {
		t.Fatal("expected some messages to be rate limited")
	}
}

func TestWebSocketRejectsBadRequests(t *testing.T) {
	s := startServer(t, time.Minute)
	a := s.guest("Alice")
	room := a.createRoom(nil)
	url := "ws" + strings.TrimPrefix(s.ts.URL, "http") + "/ws?room=" + room
	if _, resp, err := websocket.DefaultDialer.Dial(url, nil); err == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatal("unauthenticated websocket should be rejected")
	}
	h := http.Header{}
	h.Set("Authorization", "Bearer "+a.token)
	h.Set("Origin", "http://evil.example")
	if _, resp, err := websocket.DefaultDialer.Dial(url, h); err == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatal("cross-origin websocket should be rejected")
	}
	c := a.connect(room)
	c.wmu.Lock()
	_ = c.ws.WriteMessage(websocket.TextMessage, []byte("not json"))
	c.wmu.Unlock()
	c.expect("error", func(m msg) bool { return errCode(m) == "invalid_message" })
	if m := c.call("deploy_armies", map[string]any{"territory": "x", "count": 1}); errCode(m) != "no_game" {
		t.Fatalf("expected no_game, got %s", m.Payload)
	}
	// Oversized messages close the connection.
	big := strings.Repeat("x", 20000)
	c.wmu.Lock()
	_ = c.ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"ping","request_id":"`+big+`"}`))
	c.wmu.Unlock()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case _, ok := <-c.msgs:
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("oversized message did not close the connection")
		}
	}
}
