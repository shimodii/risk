package game

import (
	"encoding/json"
	"fmt"
	"sort"

	"territory-conquest/internal/game/maps"
)

// ContinentDef describes a continent and its reinforcement bonus.
type ContinentDef struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Bonus int    `json:"bonus"`
}

// TerritoryDef is the static definition of a territory on the board.
type TerritoryDef struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Continent string   `json:"continent"`
	Adjacent  []string `json:"adjacent"`
}

// Map is the validated, indexed game board.
type Map struct {
	Continents  []ContinentDef
	Territories []TerritoryDef

	byID        map[string]*TerritoryDef
	adj         map[string]map[string]bool
	continentOf map[string]string
	members     map[string][]string
	bonus       map[string]int

	// Raw is the full map document (including SVG geometry) served to clients.
	Raw json.RawMessage
}

// LoadDefaultMap parses and validates the embedded world map.
func LoadDefaultMap() (*Map, error) {
	return ParseMap(maps.World)
}

// MustDefaultMap is LoadDefaultMap for package-level initialisation and tests.
func MustDefaultMap() *Map {
	m, err := LoadDefaultMap()
	if err != nil {
		panic(err)
	}
	return m
}

// ParseMap parses a map document and validates its graph.
func ParseMap(raw []byte) (*Map, error) {
	var doc struct {
		Continents  []ContinentDef `json:"continents"`
		Territories []TerritoryDef `json:"territories"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse map: %w", err)
	}
	m := &Map{
		Continents:  doc.Continents,
		Territories: doc.Territories,
		byID:        map[string]*TerritoryDef{},
		adj:         map[string]map[string]bool{},
		continentOf: map[string]string{},
		members:     map[string][]string{},
		bonus:       map[string]int{},
		Raw:         raw,
	}
	for _, c := range doc.Continents {
		m.bonus[c.ID] = c.Bonus
	}
	for i := range m.Territories {
		t := &m.Territories[i]
		if _, dup := m.byID[t.ID]; dup {
			return nil, fmt.Errorf("duplicate territory %q", t.ID)
		}
		if _, ok := m.bonus[t.Continent]; !ok {
			return nil, fmt.Errorf("territory %q has unknown continent %q", t.ID, t.Continent)
		}
		m.byID[t.ID] = t
		m.continentOf[t.ID] = t.Continent
		m.members[t.Continent] = append(m.members[t.Continent], t.ID)
		m.adj[t.ID] = map[string]bool{}
		for _, a := range t.Adjacent {
			m.adj[t.ID][a] = true
		}
	}
	if err := m.validate(); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Map) validate() error {
	for id, nbs := range m.adj {
		if len(nbs) == 0 {
			return fmt.Errorf("territory %q has no neighbours", id)
		}
		for nb := range nbs {
			if nb == id {
				return fmt.Errorf("territory %q is adjacent to itself", id)
			}
			if _, ok := m.byID[nb]; !ok {
				return fmt.Errorf("territory %q adjacent to unknown %q", id, nb)
			}
			if !m.adj[nb][id] {
				return fmt.Errorf("adjacency %q -> %q is not symmetric", id, nb)
			}
		}
	}
	for _, c := range m.Continents {
		if len(m.members[c.ID]) == 0 {
			return fmt.Errorf("continent %q has no territories", c.ID)
		}
	}
	if len(m.Territories) == 0 {
		return fmt.Errorf("map has no territories")
	}
	seen := map[string]bool{m.Territories[0].ID: true}
	stack := []string{m.Territories[0].ID}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for nb := range m.adj[cur] {
			if !seen[nb] {
				seen[nb] = true
				stack = append(stack, nb)
			}
		}
	}
	if len(seen) != len(m.Territories) {
		return fmt.Errorf("map graph is not connected: %d of %d reachable", len(seen), len(m.Territories))
	}
	return nil
}

// Has reports whether the territory exists.
func (m *Map) Has(id string) bool { _, ok := m.byID[id]; return ok }

// Territory returns a territory definition.
func (m *Map) Territory(id string) (*TerritoryDef, bool) { t, ok := m.byID[id]; return t, ok }

// Adjacent reports whether two territories border each other.
func (m *Map) Adjacent(a, b string) bool { return m.adj[a][b] }

// ContinentOf returns the continent a territory belongs to.
func (m *Map) ContinentOf(id string) string { return m.continentOf[id] }

// ContinentMembers returns the territories of a continent.
func (m *Map) ContinentMembers(id string) []string { return m.members[id] }

// Bonus returns the reinforcement bonus of a continent.
func (m *Map) Bonus(continent string) int { return m.bonus[continent] }

// Continent returns a continent definition.
func (m *Map) Continent(id string) (ContinentDef, bool) {
	for _, c := range m.Continents {
		if c.ID == id {
			return c, true
		}
	}
	return ContinentDef{}, false
}

// IDs returns all territory IDs in a stable order.
func (m *Map) IDs() []string {
	ids := make([]string, 0, len(m.Territories))
	for _, t := range m.Territories {
		ids = append(ids, t.ID)
	}
	sort.Strings(ids)
	return ids
}

// Name returns the display name of a territory.
func (m *Map) Name(id string) string {
	if t, ok := m.byID[id]; ok {
		return t.Name
	}
	return id
}
