package game

import (
	"fmt"
	"strings"

	"mafia-bot/models"
)

func IsMafia(role models.Role) bool {
	return role == models.RoleMafia
}

func IsDoctor(role models.Role) bool {
	return role == models.RoleDoctor
}

func IsPolice(role models.Role) bool {
	return role == models.RolePolice
}

func AssignRoles(state *GameState) error {
	state.mu.Lock()
	defer state.mu.Unlock()

	if len(state.joinOrder) == 0 {
		return fmt.Errorf("no players joined")
	}

	deck := buildRoleDeck(len(state.joinOrder))
	state.random.Shuffle(len(deck), func(i, j int) {
		deck[i], deck[j] = deck[j], deck[i]
	})

	state.Round = 0
	state.LastSelfSaved = make(map[string]bool)

	for index, key := range state.joinOrder {
		player := state.Players[key]
		player.Role = deck[index]
		player.Alive = true
		player.NightActionDone = false
	}

	return nil
}

func RoleDescription(role models.Role) string {
	switch role {
	case models.RoleMafia:
		return "Blend in during the day and eliminate a villager each night. You win when Mafia equals or outnumbers Town."
	case models.RoleDoctor:
		return "Protect one player each night from a Mafia attack. You can't save yourself two nights in a row."
	case models.RolePolice:
		return "Investigate one player each night to learn whether they are Mafia or Innocent."
	default:
		return "No night action — watch reactions, spot lies in the group chat, and vote out the Mafia."
	}
}

func RoleEmoji(role models.Role) string {
	switch role {
	case models.RoleMafia:
		return "🔪"
	case models.RoleDoctor:
		return "💊"
	case models.RolePolice:
		return "🔍"
	default:
		return "🏡"
	}
}

func AllRoles() []models.Role {
	return []models.Role{
		models.RoleMafia,
		models.RoleDoctor,
		models.RolePolice,
		models.RoleVillager,
	}
}

// buildRoleDeck returns a balanced role distribution.
// For 5 players: 1 Mafia, 1 Doctor, 1 Police, 2 Villagers.
func buildRoleDeck(playerCount int) []models.Role {
	mafiaCount := 1
	switch {
	case playerCount >= 10:
		mafiaCount = max(3, playerCount/4)
	case playerCount >= 7:
		mafiaCount = 2
	default:
		mafiaCount = 1
	}

	deck := make([]models.Role, 0, playerCount)
	for range mafiaCount {
		deck = append(deck, models.RoleMafia)
	}
	if len(deck) < playerCount {
		deck = append(deck, models.RoleDoctor)
	}
	if len(deck) < playerCount {
		deck = append(deck, models.RolePolice)
	}
	for len(deck) < playerCount {
		deck = append(deck, models.RoleVillager)
	}

	return deck[:playerCount]
}

func MafiaTeamLine(self string, team []string) string {
	if len(team) <= 1 {
		return "Just you"
	}

	others := make([]string, 0, len(team)-1)
	for _, name := range team {
		if name != self {
			others = append(others, name)
		}
	}
	if len(others) == 0 {
		return "Just you"
	}
	return strings.Join(others, ", ")
}
