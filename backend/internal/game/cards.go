package game

import "fmt"

// Symbol is a territory card symbol.
type Symbol string

const (
	Infantry  Symbol = "infantry"
	Cavalry   Symbol = "cavalry"
	Artillery Symbol = "artillery"
	Wild      Symbol = "wild"
)

// Card is a territory card. Wild cards have no territory.
type Card struct {
	ID        int    `json:"id"`
	Territory string `json:"territory,omitempty"`
	Symbol    Symbol `json:"symbol"`
}

// TerritoryCardBonus is placed on a traded card's territory if the player owns it.
const TerritoryCardBonus = 2

// NewDeck builds the deck: one card per territory with symbols cycling
// infantry/cavalry/artillery, plus two wild cards when enabled.
func NewDeck(m *Map, wilds bool) []Card {
	symbols := []Symbol{Infantry, Cavalry, Artillery}
	var deck []Card
	for i, id := range m.IDs() {
		deck = append(deck, Card{ID: i + 1, Territory: id, Symbol: symbols[i%3]})
	}
	if wilds {
		n := len(deck)
		deck = append(deck, Card{ID: n + 1, Symbol: Wild}, Card{ID: n + 2, Symbol: Wild})
	}
	return deck
}

// SetValue is the number of armies the (setsTraded+1)-th traded set is worth:
// 4, 6, 8, 10, 12, 15, then +5 for every further set.
func SetValue(setsTraded int) int {
	values := []int{4, 6, 8, 10, 12, 15}
	if setsTraded < len(values) {
		return values[setsTraded]
	}
	return 15 + 5*(setsTraded-len(values)+1)
}

// IsValidSet reports whether three cards form a tradeable set: three of a
// kind, one of each, or any combination including at least one wild.
func IsValidSet(cards []Card) bool {
	if len(cards) != 3 {
		return false
	}
	counts := map[Symbol]int{}
	for _, c := range cards {
		counts[c.Symbol]++
	}
	if counts[Wild] > 0 {
		return true
	}
	if len(counts) == 1 || len(counts) == 3 {
		return true
	}
	return false
}

// FindSet returns the IDs of some valid set in a hand, if any.
func FindSet(hand []Card) ([]int, bool) {
	for i := 0; i < len(hand); i++ {
		for j := i + 1; j < len(hand); j++ {
			for k := j + 1; k < len(hand); k++ {
				if IsValidSet([]Card{hand[i], hand[j], hand[k]}) {
					return []int{hand[i].ID, hand[j].ID, hand[k].ID}, true
				}
			}
		}
	}
	return nil, false
}

// MaxHandSize is the hand size at which a player must trade before deploying
// or attacking.
const MaxHandSize = 5

func takeCards(hand []Card, ids []int) (taken, rest []Card, err error) {
	if len(ids) != 3 {
		return nil, nil, ruleErr(CodeInvalidCards, "select exactly three cards")
	}
	want := map[int]bool{}
	for _, id := range ids {
		if want[id] {
			return nil, nil, ruleErr(CodeInvalidCards, "duplicate card %d", id)
		}
		want[id] = true
	}
	for _, c := range hand {
		if want[c.ID] {
			taken = append(taken, c)
		} else {
			rest = append(rest, c)
		}
	}
	if len(taken) != 3 {
		return nil, nil, ruleErr(CodeInvalidCards, "you do not hold those cards")
	}
	if !IsValidSet(taken) {
		return nil, nil, ruleErr(CodeInvalidCards, "those cards do not form a valid set")
	}
	return taken, rest, nil
}

func describeSymbols(cards []Card) string {
	return fmt.Sprintf("%s, %s and %s", cards[0].Symbol, cards[1].Symbol, cards[2].Symbol)
}
