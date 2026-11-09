package game

import "fmt"

// RuleError is returned when an action violates the game rules. Its code is
// stable and safe to send to clients.
type RuleError struct {
	Code    string
	Message string
}

func (e *RuleError) Error() string { return e.Message }

func ruleErr(code, format string, args ...any) error {
	return &RuleError{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Error codes.
const (
	CodeNotYourTurn       = "not_your_turn"
	CodeWrongPhase        = "wrong_phase"
	CodeUnknownTerritory  = "unknown_territory"
	CodeNotOwner          = "not_owner"
	CodeInvalidCount      = "invalid_count"
	CodeNotAdjacent       = "not_adjacent"
	CodeInvalidTarget     = "invalid_target"
	CodeNotEnoughArmies   = "not_enough_armies"
	CodeInvalidDice       = "invalid_dice"
	CodePendingMove       = "pending_move"
	CodeNoPendingMove     = "no_pending_move"
	CodeMustDeploy        = "must_deploy"
	CodeMustTrade         = "must_trade"
	CodeInvalidCards      = "invalid_cards"
	CodeNotConnected      = "not_connected"
	CodeGameOver          = "game_over"
	CodeNotInGame         = "not_in_game"
	CodeEliminated        = "eliminated"
	CodeInvalidPlayerSize = "invalid_player_count"
)
