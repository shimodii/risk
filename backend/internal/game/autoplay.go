package game

import "fmt"

// AutoPlay plays the current turn passively on behalf of an absent player:
// setup armies and reinforcements are placed on the most threatened border
// territory, cards are traded when required, and the turn ends without
// attacking. It never eliminates the absent player.
func (e *Engine) AutoPlay(s *State) ([]Event, error) {
	p := s.CurrentPlayer()
	if p == nil || s.Phase == PhaseFinished {
		return nil, nil
	}
	pid := p.ID
	events := []Event{{
		Type:    "auto_turn",
		Actor:   pid,
		Message: fmt.Sprintf("%s is away; their turn is played automatically.", p.Name),
	}}
	run := func(ev []Event, err error) error {
		events = append(events, ev...)
		return err
	}

	if s.Phase == PhaseSetup {
		quota := min(s.Settings.SetupArmiesPerTurn-s.SetupPlaced, p.SetupArmies)
		if quota > 0 {
			if err := run(e.Deploy(s, pid, e.weakestBorder(s, pid), quota)); err != nil {
				return events, err
			}
		}
		return events, nil
	}

	if s.PendingMove != nil {
		if err := run(e.MoveArmies(s, pid, s.PendingMove.Min)); err != nil {
			return events, err
		}
	}
	for len(p.Cards) >= MaxHandSize && (s.Phase == PhaseReinforce || s.Phase == PhaseAttack) {
		ids, ok := FindSet(p.Cards)
		if !ok {
			break
		}
		if err := run(e.TradeCards(s, pid, ids)); err != nil {
			return events, err
		}
	}
	if s.Reinforcements > 0 && (s.Phase == PhaseReinforce || s.Phase == PhaseAttack) {
		if err := run(e.Deploy(s, pid, e.weakestBorder(s, pid), s.Reinforcements)); err != nil {
			return events, err
		}
	}
	if s.Phase == PhaseAttack || s.Phase == PhaseFortify {
		if err := run(e.EndTurn(s, pid)); err != nil {
			return events, err
		}
	}
	return events, nil
}

// weakestBorder picks the owned territory facing the most enemy armies
// relative to its own garrison.
func (e *Engine) weakestBorder(s *State, pid string) string {
	best := ""
	bestScore := -1 << 30
	for _, id := range e.Map.IDs() {
		t := s.Territories[id]
		if t.Owner != pid {
			continue
		}
		threat := 0
		for _, nb := range e.Map.byID[id].Adjacent {
			if o := s.Territories[nb]; o.Owner != pid {
				threat += o.Armies
			}
		}
		score := threat*4 - t.Armies
		if threat == 0 {
			score = -1000 - t.Armies
		}
		if score > bestScore {
			bestScore = score
			best = id
		}
	}
	return best
}
