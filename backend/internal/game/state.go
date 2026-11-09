// Package game implements the authoritative Territory Conquest rules engine.
//
// The engine is pure: it knows nothing about HTTP, WebSockets or storage.
// Every action mutates a *State in place after validating it and returns the
// public events it produced. Callers that need atomicity clone the state,
// apply the action to the clone and only keep it once it has been persisted.
package game

import (
	"encoding/json"
	"time"
)

// Phase is the explicit server-side game phase.
type Phase string

const (
	PhaseSetup     Phase = "setup"     // sequential initial army placement
	PhaseReinforce Phase = "reinforce" // deploy reinforcement armies
	PhaseAttack    Phase = "attack"
	PhaseFortify   Phase = "fortify"
	PhaseFinished  Phase = "finished"
)

// PlayerStatus describes a player's standing in the game.
type PlayerStatus string

const (
	StatusActive     PlayerStatus = "active"
	StatusEliminated PlayerStatus = "eliminated"
)

// Player is a participant in a game.
type Player struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Color       string       `json:"color"`
	Seat        int          `json:"seat"`
	Status      PlayerStatus `json:"status"`
	Cards       []Card       `json:"cards"`
	SetupArmies int          `json:"setup_armies"`
	// EliminatedBy and EliminatedTurn are set once the player is out.
	EliminatedBy   string `json:"eliminated_by,omitempty"`
	EliminatedTurn int    `json:"eliminated_turn,omitempty"`
	// Place is the final standing (1 = winner), assigned on elimination/victory.
	Place int `json:"place,omitempty"`
}

// Territory is the mutable state of a board territory.
type Territory struct {
	Owner  string `json:"owner"`
	Armies int    `json:"armies"`
}

// PendingMove is the mandatory army movement after a conquest. Min armies
// have already been moved into To; the player chooses a final total in To
// between Min and Max.
type PendingMove struct {
	From string `json:"from"`
	To   string `json:"to"`
	Min  int    `json:"min"`
	Max  int    `json:"max"`
}

// CombatResult describes the outcome of one attack action (a single roll or
// a blitz of several rolls).
type CombatResult struct {
	ID             int    `json:"id"`
	From           string `json:"from"`
	To             string `json:"to"`
	Attacker       string `json:"attacker"`
	Defender       string `json:"defender"`
	AttackerDice   []int  `json:"attacker_dice"`
	DefenderDice   []int  `json:"defender_dice"`
	AttackerLosses int    `json:"attacker_losses"`
	DefenderLosses int    `json:"defender_losses"`
	Rounds         int    `json:"rounds"`
	Conquered      bool   `json:"conquered"`
	Eliminated     string `json:"eliminated,omitempty"`
}

// Settings are the host-controlled game options.
type Settings struct {
	SetupArmiesPerTurn int  `json:"setup_armies_per_turn"`
	WildCards          bool `json:"wild_cards"`
}

// DefaultSettings returns the default game options.
func DefaultSettings() Settings {
	return Settings{SetupArmiesPerTurn: 3, WildCards: true}
}

// State is the complete authoritative state of a game.
type State struct {
	ID          string                `json:"id"`
	Phase       Phase                 `json:"phase"`
	Turn        int                   `json:"turn"`
	Current     int                   `json:"current"`
	FirstPlayer int                   `json:"first_player"`
	Players     []*Player             `json:"players"`
	Territories map[string]*Territory `json:"territories"`

	Reinforcements    int          `json:"reinforcements"`
	SetupPlaced       int          `json:"setup_placed"`
	ConqueredThisTurn bool         `json:"conquered_this_turn"`
	PendingMove       *PendingMove `json:"pending_move,omitempty"`

	Deck       []Card `json:"deck"`
	Discard    []Card `json:"discard"`
	SetsTraded int    `json:"sets_traded"`

	LastCombat *CombatResult `json:"last_combat,omitempty"`
	CombatSeq  int           `json:"combat_seq"`

	WinnerID   string     `json:"winner_id,omitempty"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Settings   Settings   `json:"settings"`
}

// Clone returns a deep copy of the state.
func (s *State) Clone() *State {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	var c State
	if err := json.Unmarshal(b, &c); err != nil {
		panic(err)
	}
	return &c
}

// Player returns a player by ID.
func (s *State) Player(id string) *Player {
	for _, p := range s.Players {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// CurrentPlayer returns the player whose turn it is.
func (s *State) CurrentPlayer() *Player {
	if s.Current < 0 || s.Current >= len(s.Players) {
		return nil
	}
	return s.Players[s.Current]
}

// TerritoryCount returns the number of territories a player owns.
func (s *State) TerritoryCount(pid string) int {
	n := 0
	for _, t := range s.Territories {
		if t.Owner == pid {
			n++
		}
	}
	return n
}

// ArmyCount returns the total armies a player has on the board.
func (s *State) ArmyCount(pid string) int {
	n := 0
	for _, t := range s.Territories {
		if t.Owner == pid {
			n += t.Armies
		}
	}
	return n
}

// ActivePlayers returns the players still in the game.
func (s *State) ActivePlayers() []*Player {
	var out []*Player
	for _, p := range s.Players {
		if p.Status == StatusActive {
			out = append(out, p)
		}
	}
	return out
}

// Event is a public, human-readable record of something that happened.
type Event struct {
	Type    string         `json:"type"`
	Actor   string         `json:"actor,omitempty"`
	Message string         `json:"message"`
	Data    map[string]any `json:"data,omitempty"`
}

// PlayerView is the public view of a player. Card contents are only included
// for the viewing player.
type PlayerView struct {
	ID             string       `json:"id"`
	Name           string       `json:"name"`
	Color          string       `json:"color"`
	Seat           int          `json:"seat"`
	Status         PlayerStatus `json:"status"`
	CardCount      int          `json:"card_count"`
	SetupArmies    int          `json:"setup_armies"`
	Territories    int          `json:"territories"`
	Armies         int          `json:"armies"`
	Reinforcements int          `json:"reinforcements_next"`
	EliminatedBy   string       `json:"eliminated_by,omitempty"`
	Place          int          `json:"place,omitempty"`
}

// View is the state as seen by one player (or a spectator when the viewer is
// empty). It never contains the deck order or other players' cards.
type View struct {
	ID                string                `json:"id"`
	Phase             Phase                 `json:"phase"`
	Turn              int                   `json:"turn"`
	CurrentPlayerID   string                `json:"current_player_id"`
	Players           []PlayerView          `json:"players"`
	Territories       map[string]*Territory `json:"territories"`
	Reinforcements    int                   `json:"reinforcements"`
	SetupPlaced       int                   `json:"setup_placed"`
	SetupQuota        int                   `json:"setup_quota"`
	ConqueredThisTurn bool                  `json:"conquered_this_turn"`
	PendingMove       *PendingMove          `json:"pending_move,omitempty"`
	DeckCount         int                   `json:"deck_count"`
	SetsTraded        int                   `json:"sets_traded"`
	NextSetValue      int                   `json:"next_set_value"`
	LastCombat        *CombatResult         `json:"last_combat,omitempty"`
	WinnerID          string                `json:"winner_id,omitempty"`
	StartedAt         time.Time             `json:"started_at"`
	FinishedAt        *time.Time            `json:"finished_at,omitempty"`
	Settings          Settings              `json:"settings"`
	MyCards           []Card                `json:"my_cards"`
}

// ViewFor builds the personalised view for a viewer.
func (s *State) ViewFor(m *Map, viewer string) View {
	v := View{
		ID:                s.ID,
		Phase:             s.Phase,
		Turn:              s.Turn,
		Territories:       s.Territories,
		Reinforcements:    s.Reinforcements,
		SetupPlaced:       s.SetupPlaced,
		ConqueredThisTurn: s.ConqueredThisTurn,
		PendingMove:       s.PendingMove,
		DeckCount:         len(s.Deck),
		SetsTraded:        s.SetsTraded,
		NextSetValue:      SetValue(s.SetsTraded),
		LastCombat:        s.LastCombat,
		WinnerID:          s.WinnerID,
		StartedAt:         s.StartedAt,
		FinishedAt:        s.FinishedAt,
		Settings:          s.Settings,
		MyCards:           []Card{},
	}
	if cp := s.CurrentPlayer(); cp != nil {
		v.CurrentPlayerID = cp.ID
		if s.Phase == PhaseSetup {
			v.SetupQuota = min(s.Settings.SetupArmiesPerTurn, cp.SetupArmies+s.SetupPlaced)
		}
	}
	for _, p := range s.Players {
		pv := PlayerView{
			ID:           p.ID,
			Name:         p.Name,
			Color:        p.Color,
			Seat:         p.Seat,
			Status:       p.Status,
			CardCount:    len(p.Cards),
			SetupArmies:  p.SetupArmies,
			Territories:  s.TerritoryCount(p.ID),
			Armies:       s.ArmyCount(p.ID),
			EliminatedBy: p.EliminatedBy,
			Place:        p.Place,
		}
		if p.Status == StatusActive {
			pv.Reinforcements = Reinforcements(s, m, p.ID)
		}
		v.Players = append(v.Players, pv)
		if p.ID == viewer {
			v.MyCards = append(v.MyCards, p.Cards...)
		}
	}
	return v
}
