package game

import (
	"fmt"

	"mafia-bot/models"
)

func EnterNight(state *GameState) int {
	state.mu.Lock()
	defer state.mu.Unlock()

	state.Round++
	state.Game.Phase = models.PhaseNight
	state.resetNightActionsLocked()
	state.resetDayStateLocked()
	return state.Round
}

func EnterDay(state *GameState) int {
	state.mu.Lock()
	defer state.mu.Unlock()

	state.Game.Phase = models.PhaseDay
	state.resetDayStateLocked()
	return state.Round
}

func EnterTrial(state *GameState, targetKey string) (*models.Player, error) {
	state.mu.Lock()
	defer state.mu.Unlock()

	target := state.Players[targetKey]
	if target == nil || !target.Alive {
		return nil, fmt.Errorf("trial target is invalid")
	}

	state.Game.Phase = models.PhaseTrial
	state.TrialTarget = targetKey
	state.TrialVotes = make(map[string]bool)
	return target, nil
}

func EnterVoting(state *GameState) *models.Player {
	state.mu.Lock()
	defer state.mu.Unlock()

	state.Game.Phase = models.PhaseVoting
	state.TrialVotes = make(map[string]bool)
	return state.Players[state.TrialTarget]
}

func EnterEnded(state *GameState) {
	state.mu.Lock()
	defer state.mu.Unlock()

	state.Game.Phase = models.PhaseEnded
}
