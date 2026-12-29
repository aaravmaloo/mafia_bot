package game

import (
	"errors"
	"fmt"
	"slices"

	"mafia-bot/models"
)

type NightResolution struct {
	Target           *models.Player
	Saved            bool
	SavedBy          *models.Player
	Eliminated       *models.Player
	VoteSummary      map[string]int
	SuccessfulSaveOn *models.Player
}

type TrialOutcome struct {
	Target     *models.Player
	Guilty     int
	NotGuilty  int
	Eliminated bool
}

func ProcessKill(state *GameState, actorKey, targetKey string) error {
	state.mu.Lock()
	defer state.mu.Unlock()

	actor := state.Players[actorKey]
	target := state.Players[targetKey]
	if actor == nil || target == nil {
		return errors.New("invalid actor or target")
	}
	if state.Game.Phase != models.PhaseNight {
		return errors.New("kills only work at night")
	}
	if !actor.Alive || !target.Alive {
		return errors.New("dead players can't use night actions")
	}
	if actor.Role != models.RoleMafia {
		return errors.New("only mafia can kill")
	}
	if target.Role == models.RoleMafia {
		return errors.New("mafia can't target their own team")
	}

	state.MafiaVotes[actorKey] = targetKey
	actor.NightActionDone = true
	return nil
}

func ProcessSave(state *GameState, actorKey, targetKey string) error {
	state.mu.Lock()
	defer state.mu.Unlock()

	actor := state.Players[actorKey]
	target := state.Players[targetKey]
	if actor == nil || target == nil {
		return errors.New("invalid actor or target")
	}
	if state.Game.Phase != models.PhaseNight {
		return errors.New("saves only work at night")
	}
	if !actor.Alive || !target.Alive {
		return errors.New("dead players can't use night actions")
	}
	if actor.Role != models.RoleDoctor {
		return errors.New("only the doctor can save")
	}
	if actorKey == targetKey && state.LastSelfSaved[actorKey] {
		return errors.New("you can't save yourself two nights in a row")
	}

	state.DoctorSaves[actorKey] = targetKey
	actor.NightActionDone = true
	return nil
}

func ProcessInvestigate(state *GameState, actorKey, targetKey string) (*models.Player, models.Role, error) {
	state.mu.Lock()
	defer state.mu.Unlock()

	actor := state.Players[actorKey]
	target := state.Players[targetKey]
	if actor == nil || target == nil {
		return nil, "", errors.New("invalid actor or target")
	}
	if state.Game.Phase != models.PhaseNight {
		return nil, "", errors.New("investigations only work at night")
	}
	if !actor.Alive || !target.Alive {
		return nil, "", errors.New("dead players can't use night actions")
	}
	if actor.Role != models.RolePolice {
		return nil, "", errors.New("only police can investigate")
	}
	if actorKey == targetKey {
		return nil, "", errors.New("you can't investigate yourself")
	}
	if actor.NightActionDone {
		return nil, "", errors.New("you already investigated someone tonight")
	}

	state.PoliceChecks[actorKey] = targetKey
	actor.NightActionDone = true
	return target, target.Role, nil
}

func AllNightActionsReceived(state *GameState) bool {
	state.mu.RLock()
	defer state.mu.RUnlock()

	for _, key := range state.joinOrder {
		player := state.Players[key]
		if !player.Alive {
			continue
		}
		switch player.Role {
		case models.RoleMafia, models.RoleDoctor, models.RolePolice:
			if !player.NightActionDone {
				return false
			}
		}
	}

	return true
}

func ProcessNightEnd(state *GameState) NightResolution {
	state.mu.Lock()
	defer state.mu.Unlock()

	summary := make(map[string]int)
	for _, targetKey := range state.MafiaVotes {
		summary[targetKey]++
	}

	var (
		targetKey string
		topVotes  int
		tied      []string
	)

	for key, votes := range summary {
		switch {
		case votes > topVotes:
			topVotes = votes
			tied = []string{key}
		case votes == topVotes:
			tied = append(tied, key)
		}
	}
	if len(tied) > 0 {
		slices.Sort(tied)
		targetKey = tied[state.random.Intn(len(tied))]
	}

	var target *models.Player
	if targetKey != "" {
		target = state.Players[targetKey]
	}

	saved := false
	var savedBy *models.Player
	if targetKey != "" {
		for doctorKey, savedKey := range state.DoctorSaves {
			if savedKey == targetKey {
				saved = true
				savedBy = state.Players[doctorKey]
				break
			}
		}
	}

	// Update consecutive self-save tracker for all doctors before clearing night state.
	nextSelfSaved := make(map[string]bool)
	for doctorKey, savedKey := range state.DoctorSaves {
		if doctorKey == savedKey {
			nextSelfSaved[doctorKey] = true
		}
	}
	state.LastSelfSaved = nextSelfSaved

	var eliminated *models.Player
	if target != nil && !saved {
		target.Alive = false
		target.NightActionDone = false
		eliminated = target
	}

	state.resetNightActionsLocked()
	state.resetDayStateLocked()

	return NightResolution{
		Target:           target,
		Saved:            saved,
		SavedBy:          savedBy,
		Eliminated:       eliminated,
		VoteSummary:      summary,
		SuccessfulSaveOn: target,
	}
}

func RegisterNomination(state *GameState, nominatorKey, targetKey string) error {
	state.mu.Lock()
	defer state.mu.Unlock()

	nominator := state.Players[nominatorKey]
	target := state.Players[targetKey]
	if nominator == nil || target == nil {
		return errors.New("invalid nominator or target")
	}
	if state.Game.Phase != models.PhaseDay {
		return errors.New("nominations only work during the day")
	}
	if !nominator.Alive || !target.Alive {
		return errors.New("only alive players take part in nominations")
	}
	if nominatorKey == targetKey {
		return errors.New("you can't nominate yourself")
	}

	delete(state.SkipVotes, nominatorKey)
	state.Nominations[nominatorKey] = targetKey
	return nil
}

func RegisterSkipVote(state *GameState, voterKey string) (votes, needed int, reached bool, err error) {
	state.mu.Lock()
	defer state.mu.Unlock()

	voter := state.Players[voterKey]
	if voter == nil {
		return 0, 0, false, errors.New("you aren't part of this game")
	}
	if state.Game.Phase != models.PhaseDay {
		return 0, 0, false, errors.New("skip votes only work during the day")
	}
	if !voter.Alive {
		return 0, 0, false, errors.New("dead players can't vote to skip")
	}

	delete(state.Nominations, voterKey)
	state.SkipVotes[voterKey] = true

	alive := 0
	for _, p := range state.Players {
		if p.Alive {
			alive++
		}
	}
	needed = alive/2 + 1
	votes = len(state.SkipVotes)
	return votes, needed, votes >= needed, nil
}

func NominationLeader(state *GameState) *models.Player {
	state.mu.Lock()
	defer state.mu.Unlock()
	return nominationLeaderLocked(state)
}

func CastTrialVote(state *GameState, voterKey string, guilty bool) error {
	state.mu.Lock()
	defer state.mu.Unlock()

	voter := state.Players[voterKey]
	if voter == nil {
		return errors.New("unknown voter")
	}
	if state.Game.Phase != models.PhaseVoting {
		return errors.New("trial votes only work during voting")
	}
	if !voter.Alive {
		return errors.New("dead players can't vote")
	}
	if voterKey == state.TrialTarget {
		return errors.New("you're on trial — you can't vote on your own verdict")
	}

	state.TrialVotes[voterKey] = guilty
	return nil
}

func AllTrialVotesReceived(state *GameState) bool {
	state.mu.RLock()
	defer state.mu.RUnlock()

	eligible := 0
	for _, key := range state.joinOrder {
		if key == state.TrialTarget {
			continue
		}
		player := state.Players[key]
		if player.Alive {
			eligible++
			if _, voted := state.TrialVotes[key]; !voted {
				return false
			}
		}
	}
	return eligible > 0
}

func ResolveTrialVote(state *GameState) TrialOutcome {
	state.mu.Lock()
	defer state.mu.Unlock()

	target := state.Players[state.TrialTarget]
	outcome := TrialOutcome{Target: target}
	for voterKey, guilty := range state.TrialVotes {
		if voterKey == state.TrialTarget {
			continue
		}
		if guilty {
			outcome.Guilty++
		} else {
			outcome.NotGuilty++
		}
	}

	if target != nil && target.Alive && outcome.Guilty > outcome.NotGuilty {
		target.Alive = false
		target.NightActionDone = false
		outcome.Eliminated = true
	}

	state.resetDayStateLocked()
	return outcome
}

func nominationLeaderLocked(state *GameState) *models.Player {
	if len(state.Nominations) == 0 {
		return nil
	}

	counts := make(map[string]int)
	bestScore := 0
	best := make([]string, 0)
	for _, targetKey := range state.Nominations {
		counts[targetKey]++
		score := counts[targetKey]
		switch {
		case score > bestScore:
			bestScore = score
			best = []string{targetKey}
		case score == bestScore:
			best = append(best, targetKey)
		}
	}

	if len(best) == 0 {
		return nil
	}
	slices.Sort(best)
	winner := best[state.random.Intn(len(best))]
	return state.Players[winner]
}

func InvestigationResult(role models.Role) string {
	if role == models.RoleMafia {
		return "MAFIA 🔴"
	}
	return "INNOCENT 🟢"
}

func NightSummaryText(resolution NightResolution) string {
	switch {
	case resolution.Target == nil:
		return "☀️ Morning breaks — nobody was attacked last night."
	case resolution.Saved:
		return "☀️ Morning breaks — nobody died last night 👀"
	default:
		return fmt.Sprintf("☀️ Morning breaks — *%s* was eliminated in the night 💀", resolution.Target.Name)
	}
}
