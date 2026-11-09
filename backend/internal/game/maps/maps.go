// Package maps embeds the generated world map (see tools/mapgen).
package maps

import _ "embed"

//go:embed world.json
var World []byte
