// Package realtime implements the WebSocket protocol: one hub per backend,
// one in-memory room actor per active room. All actions on a room are
// serialised by the room mutex, validated by the lobby service or the game
// engine, persisted transactionally and only then broadcast.
package realtime

import (
	"encoding/json"

	"territory-conquest/internal/game"
	"territory-conquest/internal/lobby"
	"territory-conquest/internal/repository"
)

// ProtocolVersion is sent in every server envelope.
const ProtocolVersion = 1

// ClientMessage is the envelope for client → server messages.
type ClientMessage struct {
	V         int             `json:"v,omitempty"`
	Type      string          `json:"type"`
	RequestID string          `json:"request_id"`
	Payload   json.RawMessage `json:"payload,omitempty"`
}

// ServerMessage is the envelope for server → client messages.
type ServerMessage struct {
	V         int    `json:"v"`
	Type      string `json:"type"`
	RequestID string `json:"request_id,omitempty"`
	Payload   any    `json:"payload,omitempty"`
}

// Client action types.
const (
	ActPing           = "ping"
	ActSync           = "sync"
	ActSetReady       = "set_ready"
	ActSetColor       = "set_color"
	ActSetName        = "set_name"
	ActUpdateSettings = "update_settings"
	ActStartGame      = "start_game"
	ActRematch        = "rematch"
	ActDeploy         = "deploy_armies"
	ActAttack         = "attack"
	ActMoveArmies     = "move_armies"
	ActEndAttack      = "end_attack"
	ActFortify        = "fortify"
	ActEndTurn        = "end_turn"
	ActTradeCards     = "trade_cards"
)

// Server message types.
const (
	MsgWelcome   = "welcome"
	MsgRoomState = "room_state"
	MsgGameState = "game_state"
	MsgLog       = "log"
	MsgCombat    = "combat_result"
	MsgPresence  = "presence"
	MsgAck       = "ack"
	MsgError     = "error"
	MsgPong      = "pong"
)

// Payloads.
type (
	readyPayload struct {
		Ready bool `json:"ready"`
	}
	colorPayload struct {
		Color string `json:"color"`
	}
	namePayload struct {
		Name string `json:"name"`
	}
	deployPayload struct {
		Territory string `json:"territory"`
		Count     int    `json:"count"`
	}
	attackPayload struct {
		From         string `json:"from_territory"`
		To           string `json:"to_territory"`
		AttackerDice int    `json:"attacker_dice"`
		Blitz        bool   `json:"blitz"`
	}
	movePayload struct {
		Count int `json:"count"`
	}
	fortifyPayload struct {
		From  string `json:"from_territory"`
		To    string `json:"to_territory"`
		Count int    `json:"count"`
	}
	tradePayload struct {
		CardIDs []int `json:"card_ids"`
	}
)

// PresenceInfo is a member's connection status.
type PresenceInfo struct {
	Connected bool `json:"connected"`
	// DisconnectedFor is the number of seconds since the player was last
	// connected (0 when connected).
	DisconnectedFor int `json:"disconnected_for"`
}

// RoomPayload is the room_state payload.
type RoomPayload struct {
	lobby.RoomView
	Presence map[string]PresenceInfo `json:"presence"`
	Grace    int                     `json:"reconnect_grace_seconds"`
}

// GamePayload is the game_state payload.
type GamePayload struct {
	Game    game.View `json:"game"`
	Version int64     `json:"version"`
}

// WelcomePayload is sent once after connecting.
type WelcomePayload struct {
	You       repository.Player     `json:"you"`
	Spectator bool                  `json:"spectator"`
	Room      RoomPayload           `json:"room"`
	Game      *GamePayload          `json:"game"`
	Log       []repository.LogEntry `json:"log"`
}

// ErrorPayload describes a rejected request.
type ErrorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// AckPayload confirms a processed request.
type AckPayload struct {
	Duplicate bool `json:"duplicate,omitempty"`
}
