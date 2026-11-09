package game

import (
	"fmt"
	"sort"
	"time"
)

// StartingArmies maps player count to the starting army total per player.
var StartingArmies = map[int]int{2: 40, 3: 35, 4: 30, 5: 25, 6: 20}

// MinPlayers and MaxPlayers bound the number of participants.
const (
	MinPlayers = 2
	MaxPlayers = 6
)

// Engine applies rules to game states. It is safe for concurrent use as long
// as each State is only mutated by one goroutine at a time.
type Engine struct {
	Map      *Map
	Dice     Roller
	Shuffler Shuffler
	Now      func() time.Time
}

// NewEngine returns an engine using cryptographic randomness.
func NewEngine(m *Map) *Engine {
	return &Engine{Map: m, Dice: CryptoRoller{}, Shuffler: CryptoShuffler{}, Now: time.Now}
}

// PlayerSeed identifies a player joining a new game.
type PlayerSeed struct {
	ID    string
	Name  string
	Color string
}

// NewGame distributes territories randomly and evenly, places one army on
// each, assigns the remaining starting armies and picks a random first player.
func (e *Engine) NewGame(id string, seeds []PlayerSeed, settings Settings) (*State, []Event, error) {
	if len(seeds) < MinPlayers || len(seeds) > MaxPlayers {
		return nil, nil, ruleErr(CodeInvalidPlayerSize, "a game needs %d to %d players", MinPlayers, MaxPlayers)
	}
	if settings.SetupArmiesPerTurn < 1 {
		settings.SetupArmiesPerTurn = 1
	}
	s := &State{
		ID:          id,
		Phase:       PhaseSetup,
		Territories: map[string]*Territory{},
		StartedAt:   e.Now().UTC(),
		Settings:    settings,
		Deck:        NewDeck(e.Map, settings.WildCards),
		Discard:     []Card{},
	}
	shuffle(e.Shuffler, s.Deck)
	for i, sd := range seeds {
		s.Players = append(s.Players, &Player{
			ID: sd.ID, Name: sd.Name, Color: sd.Color, Seat: i, Status: StatusActive, Cards: []Card{},
		})
	}

	ids := e.Map.IDs()
	shuffle(e.Shuffler, ids)
	// Deal starting from a random seat so the extra territories (when the
	// count does not divide evenly) are not always given to the same seats.
	offset := e.Shuffler.IntN(len(s.Players))
	for i, tid := range ids {
		p := s.Players[(i+offset)%len(s.Players)]
		s.Territories[tid] = &Territory{Owner: p.ID, Armies: 1}
	}
	start := StartingArmies[len(s.Players)]
	for _, p := range s.Players {
		p.SetupArmies = start - s.TerritoryCount(p.ID)
	}
	s.FirstPlayer = e.Shuffler.IntN(len(s.Players))
	s.Current = s.FirstPlayer

	events := []Event{{
		Type:    "game_started",
		Message: fmt.Sprintf("The game begins with %d players. Territories have been distributed.", len(s.Players)),
		Data:    map[string]any{"players": len(s.Players), "starting_armies": start},
	}, {
		Type:    "setup_turn",
		Actor:   s.CurrentPlayer().ID,
		Message: fmt.Sprintf("%s places armies first.", s.CurrentPlayer().Name),
	}}
	// A degenerate configuration could leave nobody with armies to place.
	if !s.anySetupLeft() {
		events = append(events, e.beginTurn(s, s.FirstPlayer)...)
	}
	return s, events, nil
}

func (s *State) anySetupLeft() bool {
	for _, p := range s.Players {
		if p.SetupArmies > 0 {
			return true
		}
	}
	return false
}

// Reinforcements computes the armies a player receives at the start of a turn.
func Reinforcements(s *State, m *Map, pid string) int {
	n := max(3, s.TerritoryCount(pid)/3)
	return n + ContinentBonus(s, m, pid)
}

// ContinentBonus sums the bonuses of continents fully controlled by a player.
func ContinentBonus(s *State, m *Map, pid string) int {
	total := 0
	for _, c := range m.Continents {
		if ControlsContinent(s, m, pid, c.ID) {
			total += c.Bonus
		}
	}
	return total
}

// ControlsContinent reports whether a player owns every territory of a continent.
func ControlsContinent(s *State, m *Map, pid, continent string) bool {
	members := m.ContinentMembers(continent)
	if len(members) == 0 {
		return false
	}
	for _, tid := range members {
		if t := s.Territories[tid]; t == nil || t.Owner != pid {
			return false
		}
	}
	return true
}

func (e *Engine) requireTurn(s *State, pid string) (*Player, error) {
	if s.Phase == PhaseFinished {
		return nil, ruleErr(CodeGameOver, "the game is over")
	}
	p := s.Player(pid)
	if p == nil {
		return nil, ruleErr(CodeNotInGame, "you are not a player in this game")
	}
	if p.Status != StatusActive {
		return nil, ruleErr(CodeEliminated, "you have been eliminated")
	}
	if cp := s.CurrentPlayer(); cp == nil || cp.ID != pid {
		return nil, ruleErr(CodeNotYourTurn, "it is not your turn")
	}
	return p, nil
}

func (e *Engine) ownedTerritory(s *State, pid, tid string) (*Territory, error) {
	if !e.Map.Has(tid) {
		return nil, ruleErr(CodeUnknownTerritory, "unknown territory %q", tid)
	}
	t := s.Territories[tid]
	if t.Owner != pid {
		return nil, ruleErr(CodeNotOwner, "you do not control %s", e.Map.Name(tid))
	}
	return t, nil
}

// Deploy places armies during setup, reinforcement, or after a mid-turn card
// trade in the attack phase.
func (e *Engine) Deploy(s *State, pid, tid string, count int) ([]Event, error) {
	p, err := e.requireTurn(s, pid)
	if err != nil {
		return nil, err
	}
	t, err := e.ownedTerritory(s, pid, tid)
	if err != nil {
		return nil, err
	}
	if count < 1 {
		return nil, ruleErr(CodeInvalidCount, "deploy at least one army")
	}
	switch s.Phase {
	case PhaseSetup:
		quota := min(s.Settings.SetupArmiesPerTurn-s.SetupPlaced, p.SetupArmies)
		if count > quota {
			return nil, ruleErr(CodeInvalidCount, "you can place %d more armies this turn", quota)
		}
		t.Armies += count
		p.SetupArmies -= count
		s.SetupPlaced += count
		events := []Event{{
			Type:    "armies_deployed",
			Actor:   pid,
			Message: fmt.Sprintf("%s placed %d %s on %s.", p.Name, count, plural(count, "army", "armies"), e.Map.Name(tid)),
			Data:    map[string]any{"territory": tid, "count": count},
		}}
		if s.SetupPlaced >= s.Settings.SetupArmiesPerTurn || p.SetupArmies == 0 {
			events = append(events, e.advanceSetup(s)...)
		}
		return events, nil
	case PhaseReinforce, PhaseAttack:
		if s.Reinforcements == 0 {
			return nil, ruleErr(CodeWrongPhase, "you have no armies to deploy")
		}
		if len(p.Cards) >= MaxHandSize {
			return nil, ruleErr(CodeMustTrade, "you hold %d cards and must trade a set first", len(p.Cards))
		}
		if count > s.Reinforcements {
			return nil, ruleErr(CodeInvalidCount, "you only have %d armies to deploy", s.Reinforcements)
		}
		t.Armies += count
		s.Reinforcements -= count
		events := []Event{{
			Type:    "armies_deployed",
			Actor:   pid,
			Message: fmt.Sprintf("%s deployed %d %s to %s.", p.Name, count, plural(count, "army", "armies"), e.Map.Name(tid)),
			Data:    map[string]any{"territory": tid, "count": count},
		}}
		if s.Reinforcements == 0 && s.Phase == PhaseReinforce {
			s.Phase = PhaseAttack
			events = append(events, Event{Type: "phase_changed", Actor: pid, Message: fmt.Sprintf("%s is on the attack.", p.Name), Data: map[string]any{"phase": PhaseAttack}})
		}
		return events, nil
	default:
		return nil, ruleErr(CodeWrongPhase, "you cannot deploy armies during the %s phase", s.Phase)
	}
}

// advanceSetup passes initial placement to the next player who still has
// armies, or starts the first real turn when everyone is done.
func (e *Engine) advanceSetup(s *State) []Event {
	s.SetupPlaced = 0
	n := len(s.Players)
	for i := 1; i <= n; i++ {
		idx := (s.Current + i) % n
		if s.Players[idx].SetupArmies > 0 {
			s.Current = idx
			return []Event{{Type: "setup_turn", Actor: s.Players[idx].ID, Message: fmt.Sprintf("%s is placing armies.", s.Players[idx].Name)}}
		}
	}
	events := []Event{{Type: "setup_complete", Message: "All starting armies are deployed. Let the conquest begin!"}}
	return append(events, e.beginTurn(s, s.FirstPlayer)...)
}

// beginTurn starts the reinforcement phase for the player at idx.
func (e *Engine) beginTurn(s *State, idx int) []Event {
	s.Current = idx
	s.Turn++
	s.Phase = PhaseReinforce
	s.ConqueredThisTurn = false
	s.PendingMove = nil
	s.SetupPlaced = 0
	p := s.Players[idx]
	base := max(3, s.TerritoryCount(p.ID)/3)
	bonus := ContinentBonus(s, e.Map, p.ID)
	s.Reinforcements = base + bonus
	msg := fmt.Sprintf("Turn %d: %s receives %d armies", s.Turn, p.Name, s.Reinforcements)
	if bonus > 0 {
		msg += fmt.Sprintf(" (including %d from continents)", bonus)
	}
	return []Event{{
		Type:    "turn_started",
		Actor:   p.ID,
		Message: msg + ".",
		Data:    map[string]any{"turn": s.Turn, "reinforcements": s.Reinforcements, "continent_bonus": bonus},
	}}
}

// TradeCards exchanges a valid set of three cards for armies.
func (e *Engine) TradeCards(s *State, pid string, cardIDs []int) ([]Event, error) {
	p, err := e.requireTurn(s, pid)
	if err != nil {
		return nil, err
	}
	switch s.Phase {
	case PhaseReinforce:
	case PhaseAttack:
		if len(p.Cards) < MaxHandSize {
			return nil, ruleErr(CodeWrongPhase, "during the attack phase you may only trade when holding %d or more cards", MaxHandSize)
		}
	default:
		return nil, ruleErr(CodeWrongPhase, "cards can only be traded during reinforcement")
	}
	if s.PendingMove != nil {
		return nil, ruleErr(CodePendingMove, "finish moving armies into the conquered territory first")
	}
	taken, rest, err := takeCards(p.Cards, cardIDs)
	if err != nil {
		return nil, err
	}
	value := SetValue(s.SetsTraded)
	s.SetsTraded++
	p.Cards = rest
	if p.Cards == nil {
		p.Cards = []Card{}
	}
	s.Discard = append(s.Discard, taken...)
	s.Reinforcements += value

	events := []Event{{
		Type:    "cards_traded",
		Actor:   pid,
		Message: fmt.Sprintf("%s traded %s for %d armies.", p.Name, describeSymbols(taken), value),
		Data:    map[string]any{"value": value, "set": s.SetsTraded},
	}}
	for _, c := range taken {
		if c.Territory == "" {
			continue
		}
		if t := s.Territories[c.Territory]; t != nil && t.Owner == pid {
			t.Armies += TerritoryCardBonus
			events = append(events, Event{
				Type:    "card_bonus",
				Actor:   pid,
				Message: fmt.Sprintf("%s gains %d bonus armies on %s.", p.Name, TerritoryCardBonus, e.Map.Name(c.Territory)),
				Data:    map[string]any{"territory": c.Territory, "count": TerritoryCardBonus},
			})
			break
		}
	}
	return events, nil
}

// AttackOptions controls a single attack action.
type AttackOptions struct {
	From  string
	To    string
	Dice  int  // number of attacker dice (1-3); ignored for blitz
	Blitz bool // keep rolling with maximum dice until conquest or exhaustion
}

// Attack resolves combat between two adjacent territories.
func (e *Engine) Attack(s *State, pid string, opt AttackOptions) ([]Event, error) {
	p, err := e.requireTurn(s, pid)
	if err != nil {
		return nil, err
	}
	if s.Phase != PhaseAttack {
		return nil, ruleErr(CodeWrongPhase, "you can only attack during the attack phase")
	}
	if s.PendingMove != nil {
		return nil, ruleErr(CodePendingMove, "move armies into your newly conquered territory first")
	}
	if len(p.Cards) >= MaxHandSize {
		return nil, ruleErr(CodeMustTrade, "you hold %d cards and must trade a set first", len(p.Cards))
	}
	if s.Reinforcements > 0 {
		return nil, ruleErr(CodeMustDeploy, "deploy your remaining %d armies first", s.Reinforcements)
	}
	from, err := e.ownedTerritory(s, pid, opt.From)
	if err != nil {
		return nil, err
	}
	if !e.Map.Has(opt.To) {
		return nil, ruleErr(CodeUnknownTerritory, "unknown territory %q", opt.To)
	}
	to := s.Territories[opt.To]
	if to.Owner == pid {
		return nil, ruleErr(CodeInvalidTarget, "you cannot attack your own territory")
	}
	if dp := s.Player(to.Owner); dp == nil || dp.Status != StatusActive {
		return nil, ruleErr(CodeInvalidTarget, "that territory is not held by an active player")
	}
	if !e.Map.Adjacent(opt.From, opt.To) {
		return nil, ruleErr(CodeNotAdjacent, "%s does not border %s", e.Map.Name(opt.From), e.Map.Name(opt.To))
	}
	if from.Armies < 2 {
		return nil, ruleErr(CodeNotEnoughArmies, "you need at least two armies to attack")
	}
	if !opt.Blitz && (opt.Dice < 1 || opt.Dice > 3 || opt.Dice > from.Armies-1) {
		return nil, ruleErr(CodeInvalidDice, "you can roll between 1 and %d dice", min(3, from.Armies-1))
	}

	defender := s.Player(to.Owner)
	s.CombatSeq++
	res := &CombatResult{ID: s.CombatSeq, From: opt.From, To: opt.To, Attacker: pid, Defender: defender.ID}
	dice := opt.Dice
	for {
		if opt.Blitz {
			dice = min(3, from.Armies-1)
		}
		ad := e.Dice.Roll(dice)
		dd := e.Dice.Roll(min(2, to.Armies))
		al, dl := ResolveDice(ad, dd)
		from.Armies -= al
		to.Armies -= dl
		res.AttackerDice, res.DefenderDice = ad, dd
		res.AttackerLosses += al
		res.DefenderLosses += dl
		res.Rounds++
		if to.Armies == 0 || !opt.Blitz || from.Armies < 2 {
			break
		}
	}

	events := []Event{}
	if to.Armies > 0 {
		events = append(events, Event{
			Type:  "combat",
			Actor: pid,
			Message: fmt.Sprintf("%s attacked %s from %s: %s lost %d, %s lost %d.",
				p.Name, e.Map.Name(opt.To), e.Map.Name(opt.From), p.Name, res.AttackerLosses, defender.Name, res.DefenderLosses),
			Data: map[string]any{"combat_id": res.ID, "from": opt.From, "to": opt.To, "defender": defender.ID},
		})
		s.LastCombat = res
		return events, nil
	}

	// Conquest: the armies that rolled in the final attack move in at once;
	// the player may then move more up to all but one.
	res.Conquered = true
	s.ConqueredThisTurn = true
	to.Owner = pid
	to.Armies = dice
	from.Armies -= dice
	if from.Armies > 1 {
		s.PendingMove = &PendingMove{From: opt.From, To: opt.To, Min: dice, Max: dice + from.Armies - 1}
	}
	events = append(events, Event{
		Type:  "territory_conquered",
		Actor: pid,
		Message: fmt.Sprintf("%s conquered %s from %s (lost %d, destroyed %d).",
			p.Name, e.Map.Name(opt.To), defender.Name, res.AttackerLosses, res.DefenderLosses),
		Data: map[string]any{"combat_id": res.ID, "from": opt.From, "to": opt.To, "defender": defender.ID},
	})
	if c := e.Map.ContinentOf(opt.To); ControlsContinent(s, e.Map, pid, c) {
		def, _ := e.Map.Continent(c)
		events = append(events, Event{
			Type:    "continent_captured",
			Actor:   pid,
			Message: fmt.Sprintf("%s now controls all of %s (+%d per turn).", p.Name, def.Name, def.Bonus),
			Data:    map[string]any{"continent": c},
		})
	}
	if s.TerritoryCount(defender.ID) == 0 {
		res.Eliminated = defender.ID
		events = append(events, e.eliminate(s, defender, p)...)
	}
	s.LastCombat = res
	if len(s.ActivePlayers()) == 1 {
		events = append(events, e.finish(s, p)...)
	}
	return events, nil
}

func (e *Engine) eliminate(s *State, victim, by *Player) []Event {
	remaining := len(s.ActivePlayers())
	victim.Status = StatusEliminated
	victim.EliminatedBy = by.ID
	victim.EliminatedTurn = s.Turn
	victim.Place = remaining
	transferred := len(victim.Cards)
	by.Cards = append(by.Cards, victim.Cards...)
	victim.Cards = []Card{}
	msg := fmt.Sprintf("%s has been eliminated by %s!", victim.Name, by.Name)
	if transferred > 0 {
		msg += fmt.Sprintf(" %s takes %d %s.", by.Name, transferred, plural(transferred, "card", "cards"))
	}
	return []Event{{
		Type:    "player_eliminated",
		Actor:   by.ID,
		Message: msg,
		Data:    map[string]any{"player": victim.ID, "cards_transferred": transferred},
	}}
}

func (e *Engine) finish(s *State, winner *Player) []Event {
	now := e.Now().UTC()
	s.Phase = PhaseFinished
	s.WinnerID = winner.ID
	s.FinishedAt = &now
	s.PendingMove = nil
	s.Reinforcements = 0
	winner.Place = 1
	return []Event{{
		Type:    "game_finished",
		Actor:   winner.ID,
		Message: fmt.Sprintf("%s has conquered the world!", winner.Name),
		Data:    map[string]any{"winner": winner.ID},
	}}
}

// MoveArmies resolves the pending post-conquest movement. Count is the final
// number of armies in the conquered territory.
func (e *Engine) MoveArmies(s *State, pid string, count int) ([]Event, error) {
	p, err := e.requireTurn(s, pid)
	if err != nil {
		return nil, err
	}
	pm := s.PendingMove
	if pm == nil {
		return nil, ruleErr(CodeNoPendingMove, "there is nothing to move")
	}
	if count < pm.Min || count > pm.Max {
		return nil, ruleErr(CodeInvalidCount, "move between %d and %d armies", pm.Min, pm.Max)
	}
	extra := count - pm.Min
	s.Territories[pm.From].Armies -= extra
	s.Territories[pm.To].Armies += extra
	s.PendingMove = nil
	return []Event{{
		Type:    "armies_moved",
		Actor:   pid,
		Message: fmt.Sprintf("%s moved %d %s into %s.", p.Name, count, plural(count, "army", "armies"), e.Map.Name(pm.To)),
		Data:    map[string]any{"from": pm.From, "to": pm.To, "count": count},
	}}, nil
}

// EndAttack moves from the attack phase to the fortification phase.
func (e *Engine) EndAttack(s *State, pid string) ([]Event, error) {
	p, err := e.requireTurn(s, pid)
	if err != nil {
		return nil, err
	}
	if s.Phase != PhaseAttack {
		return nil, ruleErr(CodeWrongPhase, "you are not in the attack phase")
	}
	if err := e.checkTurnCanAdvance(s, p); err != nil {
		return nil, err
	}
	s.Phase = PhaseFortify
	return []Event{{Type: "phase_changed", Actor: pid, Message: fmt.Sprintf("%s is fortifying.", p.Name), Data: map[string]any{"phase": PhaseFortify}}}, nil
}

func (e *Engine) checkTurnCanAdvance(s *State, p *Player) error {
	if s.PendingMove != nil {
		return ruleErr(CodePendingMove, "move armies into your newly conquered territory first")
	}
	if len(p.Cards) >= MaxHandSize {
		return ruleErr(CodeMustTrade, "you hold %d cards and must trade a set first", len(p.Cards))
	}
	if s.Reinforcements > 0 {
		return ruleErr(CodeMustDeploy, "deploy your remaining %d armies first", s.Reinforcements)
	}
	return nil
}

// FortifyPath reports whether armies can travel from one territory to another
// through a continuous chain of territories owned by the player.
func FortifyPath(s *State, m *Map, pid, from, to string) bool {
	if from == to {
		return false
	}
	seen := map[string]bool{from: true}
	queue := []string{from}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, nb := range m.byID[cur].Adjacent {
			if seen[nb] || s.Territories[nb].Owner != pid {
				continue
			}
			if nb == to {
				return true
			}
			seen[nb] = true
			queue = append(queue, nb)
		}
	}
	return false
}

// Fortify moves armies once between connected friendly territories and ends
// the turn. It may be called during the attack phase, which implicitly ends it.
func (e *Engine) Fortify(s *State, pid, from, to string, count int) ([]Event, error) {
	p, err := e.requireTurn(s, pid)
	if err != nil {
		return nil, err
	}
	if s.Phase != PhaseFortify && s.Phase != PhaseAttack {
		return nil, ruleErr(CodeWrongPhase, "you can only fortify at the end of your turn")
	}
	if err := e.checkTurnCanAdvance(s, p); err != nil {
		return nil, err
	}
	src, err := e.ownedTerritory(s, pid, from)
	if err != nil {
		return nil, err
	}
	if _, err := e.ownedTerritory(s, pid, to); err != nil {
		return nil, err
	}
	if from == to {
		return nil, ruleErr(CodeInvalidTarget, "choose two different territories")
	}
	if count < 1 || count > src.Armies-1 {
		return nil, ruleErr(CodeInvalidCount, "you can move between 1 and %d armies", src.Armies-1)
	}
	if !FortifyPath(s, e.Map, pid, from, to) {
		return nil, ruleErr(CodeNotConnected, "%s is not connected to %s through your territories", e.Map.Name(from), e.Map.Name(to))
	}
	src.Armies -= count
	s.Territories[to].Armies += count
	events := []Event{{
		Type:    "fortified",
		Actor:   pid,
		Message: fmt.Sprintf("%s fortified %s with %d %s from %s.", p.Name, e.Map.Name(to), count, plural(count, "army", "armies"), e.Map.Name(from)),
		Data:    map[string]any{"from": from, "to": to, "count": count},
	}}
	return append(events, e.endTurn(s, p)...), nil
}

// EndTurn finishes the current turn without (further) fortification.
func (e *Engine) EndTurn(s *State, pid string) ([]Event, error) {
	p, err := e.requireTurn(s, pid)
	if err != nil {
		return nil, err
	}
	if s.Phase != PhaseAttack && s.Phase != PhaseFortify {
		return nil, ruleErr(CodeWrongPhase, "you cannot end your turn during the %s phase", s.Phase)
	}
	if err := e.checkTurnCanAdvance(s, p); err != nil {
		return nil, err
	}
	return e.endTurn(s, p), nil
}

func (e *Engine) endTurn(s *State, p *Player) []Event {
	var events []Event
	if s.ConqueredThisTurn {
		if c, ok := e.drawCard(s); ok {
			p.Cards = append(p.Cards, c)
			events = append(events, Event{Type: "card_earned", Actor: p.ID, Message: fmt.Sprintf("%s earned a territory card.", p.Name)})
		}
	}
	events = append(events, Event{Type: "turn_ended", Actor: p.ID, Message: fmt.Sprintf("%s ended their turn.", p.Name)})
	return append(events, e.beginTurn(s, e.nextActive(s))...)
}

func (e *Engine) drawCard(s *State) (Card, bool) {
	if len(s.Deck) == 0 && len(s.Discard) > 0 {
		s.Deck = s.Discard
		s.Discard = []Card{}
		shuffle(e.Shuffler, s.Deck)
	}
	if len(s.Deck) == 0 {
		return Card{}, false
	}
	c := s.Deck[0]
	s.Deck = s.Deck[1:]
	return c, true
}

func (e *Engine) nextActive(s *State) int {
	n := len(s.Players)
	for i := 1; i <= n; i++ {
		idx := (s.Current + i) % n
		if s.Players[idx].Status == StatusActive {
			return idx
		}
	}
	return s.Current
}

// Standings returns players ordered by final place (winner first), then by
// territories and armies for players still active.
func Standings(s *State) []*Player {
	out := append([]*Player(nil), s.Players...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		pa, pb := a.Place, b.Place
		if pa == 0 {
			pa = 1000
		}
		if pb == 0 {
			pb = 1000
		}
		if pa != pb {
			return pa < pb
		}
		if ta, tb := s.TerritoryCount(a.ID), s.TerritoryCount(b.ID); ta != tb {
			return ta > tb
		}
		return s.ArmyCount(a.ID) > s.ArmyCount(b.ID)
	})
	return out
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
