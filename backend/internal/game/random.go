package game

import (
	"crypto/rand"
	"encoding/binary"
	mrand "math/rand/v2"
	"sort"
)

// Roller produces dice results. Production code uses CryptoRoller; tests
// inject deterministic rollers.
type Roller interface {
	Roll(n int) []int
}

// Shuffler provides randomness for setup and the card deck.
type Shuffler interface {
	IntN(n int) int
}

// CryptoRoller rolls dice using crypto/rand.
type CryptoRoller struct{}

// Roll returns n dice values in [1, 6].
func (CryptoRoller) Roll(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = cryptoIntN(6) + 1
	}
	return out
}

// CryptoShuffler is a Shuffler backed by crypto/rand.
type CryptoShuffler struct{}

// IntN returns a uniform integer in [0, n).
func (CryptoShuffler) IntN(n int) int { return cryptoIntN(n) }

func cryptoIntN(n int) int {
	if n <= 0 {
		panic("invalid argument to cryptoIntN")
	}
	var b [8]byte
	limit := ^uint64(0) - (^uint64(0) % uint64(n))
	for {
		if _, err := rand.Read(b[:]); err != nil {
			panic(err)
		}
		v := binary.LittleEndian.Uint64(b[:])
		if v < limit {
			return int(v % uint64(n))
		}
	}
}

// SeededShuffler is a deterministic Shuffler for tests.
func SeededShuffler(seed uint64) Shuffler {
	return mrand.New(mrand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
}

func shuffle[T any](r Shuffler, s []T) {
	for i := len(s) - 1; i > 0; i-- {
		j := r.IntN(i + 1)
		s[i], s[j] = s[j], s[i]
	}
}

// ScriptedRoller returns pre-programmed dice; used in tests.
type ScriptedRoller struct {
	Values []int
}

// Roll returns the next n scripted values.
func (r *ScriptedRoller) Roll(n int) []int {
	if len(r.Values) < n {
		panic("scripted roller exhausted")
	}
	out := append([]int(nil), r.Values[:n]...)
	r.Values = r.Values[n:]
	return out
}

func sortDesc(v []int) {
	sort.Sort(sort.Reverse(sort.IntSlice(v)))
}

// ResolveDice compares sorted dice pairwise; ties favour the defender.
// It returns the losses for attacker and defender. The input slices are
// sorted in place in descending order.
func ResolveDice(attacker, defender []int) (attackerLosses, defenderLosses int) {
	sortDesc(attacker)
	sortDesc(defender)
	for i := 0; i < len(attacker) && i < len(defender); i++ {
		if attacker[i] > defender[i] {
			defenderLosses++
		} else {
			attackerLosses++
		}
	}
	return attackerLosses, defenderLosses
}
