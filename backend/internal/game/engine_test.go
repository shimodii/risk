package game

import (
	"errors"
	"testing"
	"time"
)

var testMap = MustDefaultMap()

func newEngine(dice ...int) *Engine {
	return &Engine{
		Map:      testMap,
		Dice:     &ScriptedRoller{Values: dice},
		Shuffler: SeededShuffler(42),
		Now:      func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
	}
}

// boardState builds a game in the given phase where "a" owns every territory
// except those listed in others (territory -> owner). All territories hold
// one army unless overridden.
func boardState(phase Phase, others map[string]string, armies map[string]int) *State {
	s := &State{
		ID:          "g1",
		Phase:       phase,
		Turn:        1,
		Territories: map[string]*Territory{},
		Settings:    DefaultSettings(),
		Deck:        NewDeck(testMap, true),
		Discard:     []Card{},
		Players: []*Player{
			{ID: "a", Name: "Alice", Status: StatusActive, Cards: []Card{}},
			{ID: "b", Name: "Bob", Seat: 1, Status: StatusActive, Cards: []Card{}},
			{ID: "c", Name: "Cara", Seat: 2, Status: StatusActive, Cards: []Card{}},
		},
	}
	for _, id := range testMap.IDs() {
		owner := "a"
		if o, ok := others[id]; ok {
			owner = o
		}
		n := 1
		if v, ok := armies[id]; ok {
			n = v
		}
		s.Territories[id] = &Territory{Owner: owner, Armies: n}
	}
	return s
}

func ownAllExcept(owner string, ids ...string) map[string]string {
	m := map[string]string{}
	for _, id := range testMap.IDs() {
		m[id] = owner
	}
	for _, id := range ids {
		delete(m, id)
	}
	return m
}

func ruleCode(err error) string {
	var re *RuleError
	if errors.As(err, &re) {
		return re.Code
	}
	return ""
}

func expectCode(t *testing.T, err error, code string) {
	t.Helper()
	if ruleCode(err) != code {
		t.Fatalf("expected error %q, got %v", code, err)
	}
}

func must(t *testing.T) func([]Event, error) []Event {
	return func(ev []Event, err error) []Event {
		t.Helper()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return ev
	}
}

func TestMapIsValid(t *testing.T) {
	if got := len(testMap.Territories); got != 42 {
		t.Fatalf("expected 42 territories, got %d", got)
	}
	if got := len(testMap.Continents); got != 6 {
		t.Fatalf("expected 6 continents, got %d", got)
	}
	total := 0
	for _, c := range testMap.Continents {
		n := len(testMap.ContinentMembers(c.ID))
		if n < 2 {
			t.Errorf("continent %s has only %d territories", c.ID, n)
		}
		if c.Bonus <= 0 {
			t.Errorf("continent %s has no bonus", c.ID)
		}
		total += n
	}
	if total != 42 {
		t.Fatalf("continent membership covers %d territories", total)
	}
	for _, td := range testMap.Territories {
		for _, nb := range td.Adjacent {
			if !testMap.Adjacent(nb, td.ID) {
				t.Errorf("asymmetric adjacency %s -> %s", td.ID, nb)
			}
		}
	}
}

func TestParseMapRejectsAsymmetricAdjacency(t *testing.T) {
	raw := []byte(`{"continents":[{"id":"c","name":"C","bonus":1}],"territories":[
		{"id":"a","name":"A","continent":"c","adjacent":["b"]},
		{"id":"b","name":"B","continent":"c","adjacent":[]}]}`)
	if _, err := ParseMap(raw); err == nil {
		t.Fatal("expected error for asymmetric adjacency")
	}
}

func TestParseMapRejectsDisconnectedGraph(t *testing.T) {
	raw := []byte(`{"continents":[{"id":"c","name":"C","bonus":1}],"territories":[
		{"id":"a","name":"A","continent":"c","adjacent":["b"]},
		{"id":"b","name":"B","continent":"c","adjacent":["a"]},
		{"id":"x","name":"X","continent":"c","adjacent":["y"]},
		{"id":"y","name":"Y","continent":"c","adjacent":["x"]}]}`)
	if _, err := ParseMap(raw); err == nil {
		t.Fatal("expected error for disconnected graph")
	}
}

func TestNewGameDistribution(t *testing.T) {
	for n := 2; n <= 6; n++ {
		e := newEngine()
		var seeds []PlayerSeed
		for i := 0; i < n; i++ {
			seeds = append(seeds, PlayerSeed{ID: string(rune('a' + i)), Name: "P"})
		}
		s, _, err := e.NewGame("g", seeds, DefaultSettings())
		if err != nil {
			t.Fatal(err)
		}
		if s.Phase != PhaseSetup {
			t.Fatalf("expected setup phase, got %s", s.Phase)
		}
		lo, hi := 100, 0
		for _, p := range s.Players {
			c := s.TerritoryCount(p.ID)
			lo, hi = min(lo, c), max(hi, c)
			if c+p.SetupArmies != StartingArmies[n] {
				t.Errorf("%d players: player has %d territories + %d setup armies, want %d", n, c, p.SetupArmies, StartingArmies[n])
			}
		}
		if hi-lo > 1 {
			t.Errorf("%d players: uneven distribution %d..%d", n, lo, hi)
		}
		for id, terr := range s.Territories {
			if terr.Armies != 1 || terr.Owner == "" {
				t.Errorf("territory %s starts with %d armies owned by %q", id, terr.Armies, terr.Owner)
			}
		}
		if len(s.Deck) != 44 {
			t.Errorf("deck has %d cards", len(s.Deck))
		}
	}
}

func TestNewGameRejectsBadPlayerCounts(t *testing.T) {
	e := newEngine()
	_, _, err := e.NewGame("g", []PlayerSeed{{ID: "a"}}, DefaultSettings())
	expectCode(t, err, CodeInvalidPlayerSize)
	seeds := make([]PlayerSeed, 7)
	_, _, err = e.NewGame("g", seeds, DefaultSettings())
	expectCode(t, err, CodeInvalidPlayerSize)
}

func TestSetupPlacementIsSequential(t *testing.T) {
	e := newEngine()
	s, _, err := e.NewGame("g", []PlayerSeed{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}}, Settings{SetupArmiesPerTurn: 3})
	if err != nil {
		t.Fatal(err)
	}
	first := s.CurrentPlayer().ID
	other := "a"
	if first == "a" {
		other = "b"
	}
	otherTerr := ""
	firstTerr := ""
	for id, terr := range s.Territories {
		if terr.Owner == other && otherTerr == "" {
			otherTerr = id
		}
		if terr.Owner == first && firstTerr == "" {
			firstTerr = id
		}
	}
	_, err = e.Deploy(s, other, otherTerr, 1)
	expectCode(t, err, CodeNotYourTurn)
	_, err = e.Deploy(s, first, otherTerr, 1)
	expectCode(t, err, CodeNotOwner)
	_, err = e.Deploy(s, first, firstTerr, 4)
	expectCode(t, err, CodeInvalidCount)

	must(t)(e.Deploy(s, first, firstTerr, 2))
	if s.CurrentPlayer().ID != first {
		t.Fatal("turn passed before quota was used")
	}
	must(t)(e.Deploy(s, first, firstTerr, 1))
	if s.CurrentPlayer().ID != other {
		t.Fatal("setup turn did not pass to the next player")
	}

	// Drain setup completely and make sure the game proceeds to turn 1.
	for s.Phase == PhaseSetup {
		p := s.CurrentPlayer()
		var tid string
		for id, terr := range s.Territories {
			if terr.Owner == p.ID {
				tid = id
				break
			}
		}
		q := min(s.Settings.SetupArmiesPerTurn-s.SetupPlaced, p.SetupArmies)
		must(t)(e.Deploy(s, p.ID, tid, q))
	}
	if s.Phase != PhaseReinforce || s.Turn != 1 || s.Current != s.FirstPlayer {
		t.Fatalf("expected first player's reinforce turn, got phase=%s turn=%d current=%d first=%d", s.Phase, s.Turn, s.Current, s.FirstPlayer)
	}
	for _, p := range s.Players {
		if got := s.ArmyCount(p.ID); got != StartingArmies[2] {
			t.Errorf("player %s has %d armies after setup, want %d", p.ID, got, StartingArmies[2])
		}
	}
}

func TestReinforcementCalculation(t *testing.T) {
	s := boardState(PhaseReinforce, ownAllExcept("b"), nil)
	// Alice owns nothing: minimum is 3.
	if got := Reinforcements(s, testMap, "a"); got != 3 {
		t.Fatalf("minimum reinforcements: got %d", got)
	}
	// Give Alice 11 territories that do not complete any continent.
	n := 0
	for _, id := range testMap.IDs() {
		if n == 11 {
			break
		}
		c := testMap.ContinentOf(id)
		if id == testMap.ContinentMembers(c)[0] {
			continue
		}
		s.Territories[id].Owner = "a"
		n++
	}
	if got := Reinforcements(s, testMap, "a"); got != 3 {
		t.Fatalf("11 territories: got %d, want 3", got)
	}
	// 12 territories → 4.
	for _, id := range testMap.IDs() {
		if s.Territories[id].Owner == "b" && id != testMap.ContinentMembers(testMap.ContinentOf(id))[0] {
			s.Territories[id].Owner = "a"
			break
		}
	}
	if got := Reinforcements(s, testMap, "a"); got != 4 {
		t.Fatalf("12 territories: got %d, want 4", got)
	}
}

func TestContinentBonus(t *testing.T) {
	c := testMap.Continents[0]
	owned := map[string]string{}
	for _, id := range testMap.IDs() {
		owned[id] = "b"
	}
	for _, id := range testMap.ContinentMembers(c.ID) {
		delete(owned, id)
	}
	s := boardState(PhaseReinforce, owned, nil)
	if !ControlsContinent(s, testMap, "a", c.ID) {
		t.Fatal("expected Alice to control continent")
	}
	want := max(3, len(testMap.ContinentMembers(c.ID))/3) + c.Bonus
	if got := Reinforcements(s, testMap, "a"); got != want {
		t.Fatalf("got %d, want %d", got, want)
	}
	// Losing one territory removes the bonus.
	s.Territories[testMap.ContinentMembers(c.ID)[0]].Owner = "b"
	if ContinentBonus(s, testMap, "a") != 0 {
		t.Fatal("bonus should be lost")
	}
	// Owning everything grants all bonuses.
	all := boardState(PhaseReinforce, nil, nil)
	sum := 0
	for _, c := range testMap.Continents {
		sum += c.Bonus
	}
	if got := ContinentBonus(all, testMap, "a"); got != sum {
		t.Fatalf("all continents: got %d want %d", got, sum)
	}
}

func TestResolveDice(t *testing.T) {
	cases := []struct {
		a, d   []int
		al, dl int
		name   string
	}{
		{[]int{6, 4, 2}, []int{5, 3}, 0, 2, "attacker wins both"},
		{[]int{3, 3, 1}, []int{3, 2}, 1, 1, "tie favours defender"},
		{[]int{1, 2, 3}, []int{6, 6}, 2, 0, "defender wins both"},
		{[]int{6}, []int{5, 6}, 1, 0, "single attacker die compares against highest defender"},
		{[]int{2, 5, 4}, []int{4}, 0, 1, "highest dice are compared after sorting"},
		{[]int{4, 4}, []int{4, 4}, 2, 0, "all ties"},
	}
	for _, c := range cases {
		al, dl := ResolveDice(append([]int(nil), c.a...), append([]int(nil), c.d...))
		if al != c.al || dl != c.dl {
			t.Errorf("%s: got %d/%d, want %d/%d", c.name, al, dl, c.al, c.dl)
		}
	}
}

// pickBorder finds an adjacent pair (from owned by a, to owned by b).
func pickBorder(s *State, a, b string) (string, string) {
	for _, id := range testMap.IDs() {
		if s.Territories[id].Owner != a {
			continue
		}
		for _, nb := range testMap.byID[id].Adjacent {
			if s.Territories[nb].Owner == b {
				return id, nb
			}
		}
	}
	return "", ""
}

func nonAdjacent(from string) string {
	for _, id := range testMap.IDs() {
		if id != from && !testMap.Adjacent(from, id) {
			return id
		}
	}
	return ""
}

func TestAttackValidation(t *testing.T) {
	target := testMap.IDs()[0]
	from := testMap.byID[target].Adjacent[0]
	far := nonAdjacent(from)
	s := boardState(PhaseAttack, map[string]string{target: "b", far: "b"}, map[string]int{from: 5, target: 2})
	e := newEngine()

	_, err := e.Attack(s, "b", AttackOptions{From: target, To: from, Dice: 1})
	expectCode(t, err, CodeNotYourTurn)
	_, err = e.Attack(s, "a", AttackOptions{From: from, To: far, Dice: 3})
	expectCode(t, err, CodeNotAdjacent)
	_, err = e.Attack(s, "a", AttackOptions{From: target, To: from, Dice: 1})
	expectCode(t, err, CodeNotOwner)
	_, err = e.Attack(s, "a", AttackOptions{From: from, To: testMap.byID[from].Adjacent[1], Dice: 1})
	if testMap.byID[from].Adjacent[1] != target {
		expectCode(t, err, CodeInvalidTarget)
	}
	_, err = e.Attack(s, "a", AttackOptions{From: from, To: target, Dice: 4})
	expectCode(t, err, CodeInvalidDice)
	_, err = e.Attack(s, "a", AttackOptions{From: from, To: target, Dice: 0})
	expectCode(t, err, CodeInvalidDice)
	_, err = e.Attack(s, "a", AttackOptions{From: from, To: "nowhere", Dice: 1})
	expectCode(t, err, CodeUnknownTerritory)

	s.Territories[from].Armies = 1
	_, err = e.Attack(s, "a", AttackOptions{From: from, To: target, Dice: 1})
	expectCode(t, err, CodeNotEnoughArmies)
	s.Territories[from].Armies = 3
	_, err = e.Attack(s, "a", AttackOptions{From: from, To: target, Dice: 3})
	expectCode(t, err, CodeInvalidDice) // must leave one behind

	s.Phase = PhaseReinforce
	_, err = e.Attack(s, "a", AttackOptions{From: from, To: target, Dice: 1})
	expectCode(t, err, CodeWrongPhase)

	s.Phase = PhaseAttack
	s.Reinforcements = 2
	_, err = e.Attack(s, "a", AttackOptions{From: from, To: target, Dice: 1})
	expectCode(t, err, CodeMustDeploy)
}

func TestAttackAppliesServerDice(t *testing.T) {
	target := testMap.IDs()[0]
	from := testMap.byID[target].Adjacent[0]
	s := boardState(PhaseAttack, map[string]string{target: "b"}, map[string]int{from: 6, target: 3})
	// attacker rolls 6,4,2 ; defender rolls 5,5 → defender loses 1, attacker loses 1
	e := newEngine(6, 4, 2, 5, 5)
	must(t)(e.Attack(s, "a", AttackOptions{From: from, To: target, Dice: 3}))
	if s.Territories[from].Armies != 5 || s.Territories[target].Armies != 2 {
		t.Fatalf("got from=%d to=%d", s.Territories[from].Armies, s.Territories[target].Armies)
	}
	lc := s.LastCombat
	if lc == nil || lc.AttackerLosses != 1 || lc.DefenderLosses != 1 || lc.Conquered {
		t.Fatalf("unexpected combat result %+v", lc)
	}
	if lc.AttackerDice[0] != 6 || lc.DefenderDice[0] != 5 {
		t.Fatalf("dice not recorded sorted: %+v", lc)
	}
}

func TestConquestAndArmyMovement(t *testing.T) {
	target := testMap.IDs()[0]
	from := testMap.byID[target].Adjacent[0]
	s := boardState(PhaseAttack, map[string]string{target: "b", testMap.IDs()[5]: "b"}, map[string]int{from: 6, target: 1})
	e := newEngine(6, 5, 4, 1)
	must(t)(e.Attack(s, "a", AttackOptions{From: from, To: target, Dice: 3}))
	if s.Territories[target].Owner != "a" {
		t.Fatal("territory not conquered")
	}
	if s.Territories[target].Armies != 3 || s.Territories[from].Armies != 3 {
		t.Fatalf("expected 3 dice worth of armies moved in, got from=%d to=%d", s.Territories[from].Armies, s.Territories[target].Armies)
	}
	pm := s.PendingMove
	if pm == nil || pm.Min != 3 || pm.Max != 5 {
		t.Fatalf("unexpected pending move %+v", pm)
	}
	if !s.ConqueredThisTurn {
		t.Fatal("conquest flag not set")
	}
	// Blocked until resolved.
	_, err := e.EndTurn(s, "a")
	expectCode(t, err, CodePendingMove)
	_, err = e.MoveArmies(s, "a", 6)
	expectCode(t, err, CodeInvalidCount)
	_, err = e.MoveArmies(s, "a", 2)
	expectCode(t, err, CodeInvalidCount)
	must(t)(e.MoveArmies(s, "a", 5))
	if s.Territories[target].Armies != 5 || s.Territories[from].Armies != 1 {
		t.Fatalf("after move from=%d to=%d", s.Territories[from].Armies, s.Territories[target].Armies)
	}
	if s.PendingMove != nil {
		t.Fatal("pending move not cleared")
	}
	_, err = e.MoveArmies(s, "a", 1)
	expectCode(t, err, CodeNoPendingMove)
}

func TestConquestWithoutSpareArmiesSkipsMove(t *testing.T) {
	target := testMap.IDs()[0]
	from := testMap.byID[target].Adjacent[0]
	s := boardState(PhaseAttack, map[string]string{target: "b", testMap.IDs()[5]: "b"}, map[string]int{from: 2, target: 1})
	e := newEngine(6, 1)
	must(t)(e.Attack(s, "a", AttackOptions{From: from, To: target, Dice: 1}))
	if s.PendingMove != nil {
		t.Fatal("no pending move expected when only one army could move")
	}
	if s.Territories[from].Armies != 1 || s.Territories[target].Armies != 1 {
		t.Fatalf("from=%d to=%d", s.Territories[from].Armies, s.Territories[target].Armies)
	}
}

func TestBlitzStopsWhenAttackerExhausted(t *testing.T) {
	target := testMap.IDs()[0]
	from := testMap.byID[target].Adjacent[0]
	s := boardState(PhaseAttack, map[string]string{target: "b"}, map[string]int{from: 3, target: 5})
	// Round 1: attacker 2 dice (1,1) vs defender (6,6): attacker loses 2 → 1 army left.
	e := newEngine(1, 1, 6, 6)
	must(t)(e.Attack(s, "a", AttackOptions{From: from, To: target, Blitz: true}))
	if s.Territories[from].Armies != 1 || s.Territories[target].Owner != "b" {
		t.Fatalf("unexpected blitz outcome %+v", s.Territories[from])
	}
	if s.LastCombat.Rounds != 1 {
		t.Fatalf("rounds = %d", s.LastCombat.Rounds)
	}
}

func TestBlitzConquers(t *testing.T) {
	target := testMap.IDs()[0]
	from := testMap.byID[target].Adjacent[0]
	s := boardState(PhaseAttack, map[string]string{target: "b", testMap.IDs()[7]: "b"}, map[string]int{from: 10, target: 4})
	e := newEngine(6, 6, 6, 1, 1, 6, 6, 6, 1, 1)
	must(t)(e.Attack(s, "a", AttackOptions{From: from, To: target, Blitz: true}))
	if s.Territories[target].Owner != "a" || s.LastCombat.Rounds != 2 || !s.LastCombat.Conquered {
		t.Fatalf("blitz did not conquer: %+v", s.LastCombat)
	}
}

func TestFortificationPaths(t *testing.T) {
	ids := testMap.IDs()
	// Alice owns everything; cut a territory off by surrounding it with Bob.
	island := ids[0]
	others := map[string]string{}
	for _, nb := range testMap.byID[island].Adjacent {
		others[nb] = "b"
	}
	s := boardState(PhaseFortify, others, map[string]int{island: 4})
	e := newEngine()
	far := ""
	for _, id := range ids {
		if s.Territories[id].Owner == "a" && id != island {
			far = id
			break
		}
	}
	if FortifyPath(s, testMap, "a", island, far) {
		t.Fatal("isolated territory should not reach others")
	}
	_, err := e.Fortify(s, "a", island, far, 1)
	expectCode(t, err, CodeNotConnected)

	// Distant but connected territories are valid.
	s2 := boardState(PhaseFortify, nil, map[string]int{ids[0]: 5})
	a, b := ids[0], ""
	for _, id := range ids {
		if !testMap.Adjacent(a, id) && id != a {
			b = id
			break
		}
	}
	if !FortifyPath(s2, testMap, "a", a, b) {
		t.Fatal("expected a path through friendly territories")
	}
	_, err = e.Fortify(s2, "a", a, b, 5)
	expectCode(t, err, CodeInvalidCount) // must leave one behind
	_, err = e.Fortify(s2, "a", a, a, 1)
	expectCode(t, err, CodeInvalidTarget)
}

func TestFortifyEndsTurn(t *testing.T) {
	ids := testMap.IDs()
	s := boardState(PhaseFortify, map[string]string{ids[10]: "b", ids[11]: "c"}, map[string]int{ids[0]: 5})
	e := newEngine()
	to := testMap.byID[ids[0]].Adjacent[0]
	if s.Territories[to].Owner != "a" {
		t.Skip("map layout changed")
	}
	must(t)(e.Fortify(s, "a", ids[0], to, 3))
	if s.Territories[ids[0]].Armies != 2 || s.Territories[to].Armies != 4 {
		t.Fatalf("fortify moved wrong amounts")
	}
	if s.CurrentPlayer().ID != "b" || s.Phase != PhaseReinforce || s.Turn != 2 {
		t.Fatalf("turn did not pass: current=%s phase=%s turn=%d", s.CurrentPlayer().ID, s.Phase, s.Turn)
	}
	// Only once per turn: the next action belongs to Bob.
	_, err := e.Fortify(s, "a", ids[0], to, 1)
	expectCode(t, err, CodeNotYourTurn)
}

func TestTurnTransitions(t *testing.T) {
	ids := testMap.IDs()
	s := boardState(PhaseReinforce, map[string]string{ids[1]: "b", ids[2]: "c"}, nil)
	e := newEngine()
	s.Reinforcements = 3
	_, err := e.EndTurn(s, "a")
	expectCode(t, err, CodeWrongPhase)
	_, err = e.EndAttack(s, "a")
	expectCode(t, err, CodeWrongPhase)
	must(t)(e.Deploy(s, "a", ids[0], 3))
	if s.Phase != PhaseAttack {
		t.Fatalf("deploying all reinforcements should start attack phase, got %s", s.Phase)
	}
	must(t)(e.EndAttack(s, "a"))
	if s.Phase != PhaseFortify {
		t.Fatal("expected fortify phase")
	}
	must(t)(e.EndTurn(s, "a"))
	if s.CurrentPlayer().ID != "b" || s.Phase != PhaseReinforce || s.Reinforcements != 3 {
		t.Fatalf("got current=%s phase=%s reinf=%d", s.CurrentPlayer().ID, s.Phase, s.Reinforcements)
	}
	// Eliminated players are skipped.
	s.Players[2].Status = StatusEliminated
	s.Territories[ids[2]].Owner = "a"
	s.Reinforcements = 0
	s.Phase = PhaseAttack
	must(t)(e.EndTurn(s, "b"))
	if s.CurrentPlayer().ID != "a" {
		t.Fatalf("expected turn to skip eliminated player, got %s", s.CurrentPlayer().ID)
	}
	if len(s.Players[1].Cards) != 0 {
		t.Fatal("no card should be earned without a conquest")
	}
}

func TestCardEarnedAfterConquest(t *testing.T) {
	ids := testMap.IDs()
	s := boardState(PhaseAttack, map[string]string{ids[1]: "b", ids[2]: "c"}, nil)
	e := newEngine()
	s.ConqueredThisTurn = true
	deck := len(s.Deck)
	must(t)(e.EndTurn(s, "a"))
	if len(s.Players[0].Cards) != 1 || len(s.Deck) != deck-1 {
		t.Fatalf("expected one card drawn, hand=%d deck=%d", len(s.Players[0].Cards), len(s.Deck))
	}
}

func TestPlayerEliminationAndVictory(t *testing.T) {
	ids := testMap.IDs()
	target := ids[0]
	from := testMap.byID[target].Adjacent[0]
	cTerr := ids[20]
	if cTerr == from || cTerr == target {
		cTerr = ids[21]
	}
	s := boardState(PhaseAttack, map[string]string{target: "b", cTerr: "c"}, map[string]int{from: 3, target: 1})
	s.Players[1].Cards = []Card{{ID: 1, Symbol: Infantry}, {ID: 2, Symbol: Cavalry}}
	e := newEngine(6, 1)
	ev := must(t)(e.Attack(s, "a", AttackOptions{From: from, To: target, Dice: 1}))
	if s.Players[1].Status != StatusEliminated || s.Players[1].EliminatedBy != "a" {
		t.Fatal("Bob should be eliminated")
	}
	if len(s.Players[0].Cards) != 2 || len(s.Players[1].Cards) != 0 {
		t.Fatal("cards should transfer to the conqueror")
	}
	if s.LastCombat.Eliminated != "b" {
		t.Fatal("combat result should record the elimination")
	}
	found := false
	for _, x := range ev {
		if x.Type == "player_eliminated" {
			found = true
		}
	}
	if !found || s.Phase == PhaseFinished {
		t.Fatal("expected elimination event without victory")
	}
	must(t)(e.MoveArmies(s, "a", s.PendingMove.Min))

	// Now take Cara's last territory to win.
	var src string
	for _, nb := range testMap.byID[cTerr].Adjacent {
		if s.Territories[nb].Owner == "a" {
			src = nb
			break
		}
	}
	s.Territories[src].Armies = 4
	s.Territories[cTerr].Armies = 1
	e.Dice = &ScriptedRoller{Values: []int{6, 6, 6, 1}}
	must(t)(e.Attack(s, "a", AttackOptions{From: src, To: cTerr, Dice: 3}))
	if s.Phase != PhaseFinished || s.WinnerID != "a" || s.FinishedAt == nil {
		t.Fatalf("expected victory, phase=%s winner=%s", s.Phase, s.WinnerID)
	}
	if s.TerritoryCount("a") != len(ids) {
		t.Fatal("winner should own every territory")
	}
	if s.PendingMove != nil {
		t.Fatal("no movement should be pending after victory")
	}
	st := Standings(s)
	if st[0].ID != "a" || st[0].Place != 1 || st[1].ID != "c" || st[2].ID != "b" {
		t.Fatalf("unexpected standings %s %s %s", st[0].ID, st[1].ID, st[2].ID)
	}
	_, err := e.EndTurn(s, "a")
	expectCode(t, err, CodeGameOver)
}

func TestCardSets(t *testing.T) {
	inf := Card{Symbol: Infantry}
	cav := Card{Symbol: Cavalry}
	art := Card{Symbol: Artillery}
	wild := Card{Symbol: Wild}
	valid := [][]Card{{inf, inf, inf}, {inf, cav, art}, {inf, inf, wild}, {wild, wild, cav}}
	invalid := [][]Card{{inf, inf, cav}, {cav, art, art}, {inf, cav}}
	for _, v := range valid {
		if !IsValidSet(v) {
			t.Errorf("expected valid: %v", v)
		}
	}
	for _, v := range invalid {
		if IsValidSet(v) {
			t.Errorf("expected invalid: %v", v)
		}
	}
	want := []int{4, 6, 8, 10, 12, 15, 20, 25}
	for i, w := range want {
		if got := SetValue(i); got != w {
			t.Errorf("SetValue(%d) = %d, want %d", i, got, w)
		}
	}
}

func TestTradeCards(t *testing.T) {
	ids := testMap.IDs()
	s := boardState(PhaseReinforce, map[string]string{ids[5]: "b", ids[6]: "c"}, nil)
	s.Reinforcements = 3
	s.Players[0].Cards = []Card{
		{ID: 1, Territory: ids[0], Symbol: Infantry},
		{ID: 2, Territory: ids[5], Symbol: Cavalry},
		{ID: 3, Territory: ids[1], Symbol: Artillery},
		{ID: 4, Territory: ids[2], Symbol: Infantry},
		{ID: 5, Territory: ids[3], Symbol: Infantry},
	}
	e := newEngine()
	// Five cards: deploying is blocked until a trade.
	_, err := e.Deploy(s, "a", ids[0], 1)
	expectCode(t, err, CodeMustTrade)
	_, err = e.TradeCards(s, "a", []int{1, 4, 2})
	expectCode(t, err, CodeInvalidCards)
	_, err = e.TradeCards(s, "a", []int{1, 1, 4})
	expectCode(t, err, CodeInvalidCards)
	_, err = e.TradeCards(s, "a", []int{1, 4, 99})
	expectCode(t, err, CodeInvalidCards)

	must(t)(e.TradeCards(s, "a", []int{1, 2, 3}))
	if s.Reinforcements != 3+4 {
		t.Fatalf("reinforcements = %d", s.Reinforcements)
	}
	if s.Territories[ids[0]].Armies != 1+TerritoryCardBonus {
		t.Fatalf("territory bonus not applied: %d", s.Territories[ids[0]].Armies)
	}
	if s.Territories[ids[5]].Armies != 1 {
		t.Fatal("bonus must not apply to territories owned by others")
	}
	if len(s.Players[0].Cards) != 2 || len(s.Discard) != 3 || s.SetsTraded != 1 {
		t.Fatal("cards not moved to discard")
	}
	// Second set would be worth 6.
	if SetValue(s.SetsTraded) != 6 {
		t.Fatal("set value did not increase")
	}
	// Trading in the fortify phase is not allowed.
	s.Phase = PhaseFortify
	s.Players[0].Cards = append(s.Players[0].Cards, Card{ID: 9, Symbol: Infantry})
	_, err = e.TradeCards(s, "a", []int{4, 5, 9})
	expectCode(t, err, CodeWrongPhase)
}

func TestForcedTradeAfterElimination(t *testing.T) {
	ids := testMap.IDs()
	target := ids[0]
	from := testMap.byID[target].Adjacent[0]
	s := boardState(PhaseAttack, map[string]string{target: "b", ids[30]: "c"}, map[string]int{from: 2, target: 1})
	s.Players[0].Cards = []Card{{ID: 1, Symbol: Infantry}, {ID: 2, Symbol: Infantry}, {ID: 3, Symbol: Cavalry}}
	s.Players[1].Cards = []Card{{ID: 4, Symbol: Artillery}, {ID: 5, Symbol: Cavalry}, {ID: 6, Symbol: Infantry}}
	e := newEngine(6, 1)
	must(t)(e.Attack(s, "a", AttackOptions{From: from, To: target, Dice: 1}))
	if len(s.Players[0].Cards) != 6 {
		t.Fatal("expected six cards after elimination")
	}
	other := ""
	for _, nb := range testMap.byID[ids[30]].Adjacent {
		if s.Territories[nb].Owner == "a" {
			other = nb
		}
	}
	s.Territories[other].Armies = 5
	_, err := e.Attack(s, "a", AttackOptions{From: other, To: ids[30], Dice: 1})
	expectCode(t, err, CodeMustTrade)
	must(t)(e.TradeCards(s, "a", []int{1, 2, 6}))
	_, err = e.Attack(s, "a", AttackOptions{From: other, To: ids[30], Dice: 1})
	expectCode(t, err, CodeMustDeploy)
	must(t)(e.Deploy(s, "a", other, s.Reinforcements))
	if s.Phase != PhaseAttack {
		t.Fatal("deploying traded armies must keep the attack phase")
	}
	e.Dice = &ScriptedRoller{Values: []int{1, 6}}
	must(t)(e.Attack(s, "a", AttackOptions{From: other, To: ids[30], Dice: 1}))
}

func TestDeckReshufflesDiscard(t *testing.T) {
	ids := testMap.IDs()
	s := boardState(PhaseAttack, map[string]string{ids[1]: "b", ids[2]: "c"}, nil)
	s.Deck = []Card{}
	s.Discard = []Card{{ID: 7, Symbol: Cavalry}}
	s.ConqueredThisTurn = true
	e := newEngine()
	must(t)(e.EndTurn(s, "a"))
	if len(s.Players[0].Cards) != 1 || s.Players[0].Cards[0].ID != 7 {
		t.Fatal("expected discard to be reshuffled into deck")
	}
}

func TestViewHidesPrivateCards(t *testing.T) {
	s := boardState(PhaseReinforce, map[string]string{testMap.IDs()[1]: "b"}, nil)
	s.Players[0].Cards = []Card{{ID: 1, Symbol: Infantry}}
	s.Players[1].Cards = []Card{{ID: 2, Symbol: Cavalry}, {ID: 3, Symbol: Wild}}
	v := s.ViewFor(testMap, "a")
	if len(v.MyCards) != 1 || v.MyCards[0].ID != 1 {
		t.Fatal("viewer should see own cards only")
	}
	if v.Players[1].CardCount != 2 {
		t.Fatal("card counts should be public")
	}
	spectator := s.ViewFor(testMap, "")
	if len(spectator.MyCards) != 0 {
		t.Fatal("spectators must not see cards")
	}
}

func TestAutoPlayTakesPassiveTurn(t *testing.T) {
	ids := testMap.IDs()
	s := boardState(PhaseReinforce, ownAllExcept("b", ids[0], ids[1]), nil)
	s.Current = 1 // Bob
	s.Reinforcements = 5
	s.Players[1].Cards = []Card{{ID: 1, Symbol: Infantry}, {ID: 2, Symbol: Infantry}, {ID: 3, Symbol: Infantry}, {ID: 4, Symbol: Cavalry}, {ID: 5, Symbol: Cavalry}}
	before := s.ArmyCount("b")
	e := newEngine()
	if _, err := e.AutoPlay(s); err != nil {
		t.Fatal(err)
	}
	if s.CurrentPlayer().ID == "b" {
		t.Fatal("auto play should end the turn")
	}
	if got := s.ArmyCount("b"); got < before+5 {
		t.Fatalf("reinforcements not deployed: %d -> %d", before, got)
	}
	if len(s.Players[1].Cards) >= MaxHandSize {
		t.Fatal("auto play should trade when holding too many cards")
	}
	if s.Players[1].Status != StatusActive {
		t.Fatal("auto play must not eliminate the player")
	}
}

func TestAutoPlaySetup(t *testing.T) {
	e := newEngine()
	s, _, err := e.NewGame("g", []PlayerSeed{{ID: "a"}, {ID: "b"}}, Settings{SetupArmiesPerTurn: 5})
	if err != nil {
		t.Fatal(err)
	}
	first := s.CurrentPlayer().ID
	if _, err := e.AutoPlay(s); err != nil {
		t.Fatal(err)
	}
	if s.CurrentPlayer().ID == first || s.Player(first).SetupArmies != StartingArmies[2]-21-5 {
		t.Fatalf("auto setup placement did not complete the setup turn")
	}
}

func TestCloneIsDeep(t *testing.T) {
	s := boardState(PhaseAttack, nil, nil)
	c := s.Clone()
	c.Territories[testMap.IDs()[0]].Armies = 99
	c.Players[0].Cards = append(c.Players[0].Cards, Card{ID: 1})
	if s.Territories[testMap.IDs()[0]].Armies == 99 || len(s.Players[0].Cards) != 0 {
		t.Fatal("clone shares memory with original")
	}
}
