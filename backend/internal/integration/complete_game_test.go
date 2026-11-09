package integration

import (
	"net/http"
	"testing"
	"time"

	"territory-conquest/internal/game"
)

// botStep performs one sensible action for the player whose turn it is.
func botStep(t *testing.T, c *conn, v *game.View) {
	t.Helper()
	me := c.p.ID
	owned := ownedBy(v, me)
	enemyNeighbours := func(id string) []string {
		td, _ := worldMap.Territory(id)
		var out []string
		for _, nb := range td.Adjacent {
			if v.Territories[nb].Owner != me {
				out = append(out, nb)
			}
		}
		return out
	}
	// Strongest territory that borders an enemy.
	front := ""
	for _, id := range owned {
		if len(enemyNeighbours(id)) > 0 && (front == "" || v.Territories[id].Armies > v.Territories[front].Armies) {
			front = id
		}
	}

	switch {
	case v.Phase == game.PhaseSetup:
		c.mustOK("deploy_armies", map[string]any{"territory": front, "count": v.SetupQuota - v.SetupPlaced})
	case v.PendingMove != nil:
		c.mustOK("move_armies", map[string]any{"count": v.PendingMove.Max})
	case len(v.MyCards) >= game.MaxHandSize || (v.Phase == game.PhaseReinforce && len(v.MyCards) >= 3 && hasSet(v.MyCards)):
		ids, _ := game.FindSet(v.MyCards)
		c.mustOK("trade_cards", map[string]any{"card_ids": ids})
	case v.Reinforcements > 0:
		c.mustOK("deploy_armies", map[string]any{"territory": front, "count": v.Reinforcements})
	case v.Phase == game.PhaseAttack:
		target := ""
		for _, nb := range enemyNeighbours(front) {
			if target == "" || v.Territories[nb].Armies < v.Territories[target].Armies {
				target = nb
			}
		}
		if front != "" && target != "" && v.Territories[front].Armies >= 2 && v.Territories[front].Armies > v.Territories[target].Armies {
			c.mustOK("attack", map[string]any{"from_territory": front, "to_territory": target, "attacker_dice": 3, "blitz": true})
		} else {
			c.mustOK("end_turn", nil)
		}
	default:
		c.mustOK("end_turn", nil)
	}
}

func hasSet(cards []game.Card) bool {
	_, ok := game.FindSet(cards)
	return ok
}

func TestCompleteGameToVictory(t *testing.T) {
	if testing.Short() {
		t.Skip("long game simulation")
	}
	s := startServer(t, time.Minute)
	host, p2, p3 := s.guest("Ada"), s.guest("Brann"), s.guest("Cyra")
	room := host.createRoom(map[string]any{"max_players": 3, "setup_armies_per_turn": 10})
	p2.join(room)
	p3.join(room)
	conns := []*conn{host.connect(room), p2.connect(room), p3.connect(room)}
	conns[1].mustOK("set_ready", map[string]bool{"ready": true})
	conns[2].mustOK("set_ready", map[string]bool{"ready": true})
	conns[0].mustOK("start_game", nil)
	for _, c := range conns {
		c.waitState(func(v *game.View) bool { return v.Phase == game.PhaseSetup })
	}

	start := time.Now()
	actions := 0
	eliminated := 0
	for actions < 20000 {
		v := conns[0].view()
		if v.Phase == game.PhaseFinished {
			break
		}
		var cur *conn
		for _, c := range conns {
			if c.p.ID == v.CurrentPlayerID {
				cur = c
			}
		}
		// Make sure the acting client has caught up with the latest version.
		cur.waitState(func(cv *game.View) bool { return cv.Turn == v.Turn && cv.CurrentPlayerID == v.CurrentPlayerID })
		cv := cur.view()
		botStep(t, cur, cv)
		actions++
		// Wait until the host connection has seen this action's effect.
		target := cur.view()
		conns[0].waitState(func(hv *game.View) bool {
			return hv.Turn == target.Turn && hv.Phase == target.Phase && hv.CurrentPlayerID == target.CurrentPlayerID &&
				hv.Reinforcements == target.Reinforcements && hv.SetupPlaced == target.SetupPlaced
		})
	}
	final := conns[0].waitState(func(v *game.View) bool { return v.Phase == game.PhaseFinished })
	for _, p := range final.Players {
		if p.Status == game.StatusEliminated {
			eliminated++
		}
	}
	t.Logf("game finished after %d actions, %d turns in %s", actions, final.Turn, time.Since(start).Round(time.Millisecond))

	if final.WinnerID == "" || eliminated != 2 {
		t.Fatalf("expected a winner and two eliminations, got winner=%q eliminated=%d", final.WinnerID, eliminated)
	}
	if n := len(ownedBy(final, final.WinnerID)); n != 42 {
		t.Fatalf("winner owns %d territories", n)
	}
	for _, c := range conns {
		v := c.waitState(func(v *game.View) bool { return v.Phase == game.PhaseFinished })
		if v.WinnerID != final.WinnerID {
			t.Fatal("clients disagree on the winner")
		}
	}

	// The room is finished; further actions are rejected; the host can rematch.
	_, body := s.do("GET", "/api/rooms/"+room, "", nil)
	if body["status"] != "finished" {
		t.Fatalf("room status %v", body["status"])
	}
	var winnerConn *conn
	for _, c := range conns {
		if c.p.ID == final.WinnerID {
			winnerConn = c
		}
	}
	if m := winnerConn.call("end_turn", nil); errCode(m) != game.CodeGameOver {
		t.Fatalf("expected game_over, got %s", m.Payload)
	}
	code, hist := s.do("GET", "/api/games/"+final.ID+"/history?limit=500", "", nil)
	if code != http.StatusOK || len(hist["events"].([]any)) == 0 {
		t.Fatal("history missing")
	}
	conns[0].mustOK("rematch", nil)
	conns[1].expect("room_state", func(m msg) bool { return contains(m.Payload, `"status":"lobby"`) })
}

func contains(b []byte, s string) bool {
	return len(b) >= len(s) && (string(b) == s || indexOf(string(b), s) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
