package game

import (
	"testing"

	"mafia-bot/models"

	"go.mau.fi/whatsmeow/types"
)

func makeFivePlayerGame(t *testing.T) (*GameState, []*models.Player) {
	t.Helper()
	group := types.NewJID("1203630001", types.GroupServer)
	names := []string{"Aarav", "Priya", "Rohan", "Maya", "Kabir"}
	jids := make([]types.JID, len(names))
	for i := range names {
		jids[i] = types.NewJID("91980000000"+string(rune('1'+i)), types.DefaultUserServer)
	}

	state := NewGameState(group, jids[0])
	players := make([]*models.Player, len(names))
	for i, name := range names {
		p, joined := state.AddPlayer(jids[i], name)
		if !joined {
			t.Fatalf("expected %s to join as new player", name)
		}
		players[i] = p
	}
	return state, players
}

func TestFivePlayerRoleDistribution(t *testing.T) {
	state, _ := makeFivePlayerGame(t)
	if err := AssignRoles(state); err != nil {
		t.Fatalf("AssignRoles: %v", err)
	}

	counts := map[models.Role]int{}
	for _, p := range state.JoinedPlayers() {
		counts[p.Role]++
	}
	if counts[models.RoleMafia] != 1 {
		t.Fatalf("mafia count = %d, want 1", counts[models.RoleMafia])
	}
	if counts[models.RoleDoctor] != 1 {
		t.Fatalf("doctor count = %d, want 1", counts[models.RoleDoctor])
	}
	if counts[models.RolePolice] != 1 {
		t.Fatalf("police count = %d, want 1", counts[models.RolePolice])
	}
	if counts[models.RoleVillager] != 2 {
		t.Fatalf("villager count = %d, want 2", counts[models.RoleVillager])
	}

	// Night 1 kill must NOT immediately end a 5-player game (1 Mafia vs 3 Town remains).
	EnterNight(state)
	var mafia, villager *models.Player
	for _, p := range state.JoinedPlayers() {
		if p.Role == models.RoleMafia {
			mafia = p
		} else if p.Role == models.RoleVillager && villager == nil {
			villager = p
		}
	}
	if err := ProcessKill(state, NormalizeJID(mafia.JID), NormalizeJID(villager.JID)); err != nil {
		t.Fatalf("ProcessKill: %v", err)
	}
	res := ProcessNightEnd(state)
	if res.Eliminated != villager {
		t.Fatalf("expected villager to be eliminated")
	}
	if w := CheckWin(state); w != WinnerNone {
		t.Fatalf("winner after Night 1 = %q, want %q", w, WinnerNone)
	}
}

func TestDoctorNoConsecutiveSelfSaveAndPoliceSingleCheck(t *testing.T) {
	state, players := makeFivePlayerGame(t)
	players[0].Role = models.RoleMafia
	players[1].Role = models.RoleDoctor
	players[2].Role = models.RolePolice
	players[3].Role = models.RoleVillager
	players[4].Role = models.RoleVillager

	EnterNight(state)
	docKey := NormalizeJID(players[1].JID)
	polKey := NormalizeJID(players[2].JID)

	// Night 1: Doctor saves self -> allowed.
	if err := ProcessSave(state, docKey, docKey); err != nil {
		t.Fatalf("Night 1 self-save failed: %v", err)
	}

	// Night 1: Police investigates self -> rejected.
	if _, _, err := ProcessInvestigate(state, polKey, polKey); err == nil {
		t.Fatal("expected police self-investigation error")
	}
	// Night 1: Police investigates Mafia -> succeeds once.
	if _, role, err := ProcessInvestigate(state, polKey, NormalizeJID(players[0].JID)); err != nil || role != models.RoleMafia {
		t.Fatalf("first investigate = (%v, %v), want (Mafia, nil)", role, err)
	}
	// Night 1: Police second investigation -> rejected!
	if _, _, err := ProcessInvestigate(state, polKey, NormalizeJID(players[3].JID)); err == nil {
		t.Fatal("expected duplicate police investigation to be rejected")
	}

	ProcessNightEnd(state)

	// Night 2: Doctor self-save -> rejected & excluded from eligible targets.
	EnterNight(state)
	for _, target := range state.EligibleNightTargets(players[1]) {
		if NormalizeJID(target.JID) == docKey {
			t.Fatal("doctor should be excluded from Night 2 eligible targets after Night 1 self-save")
		}
	}
	if err := ProcessSave(state, docKey, docKey); err == nil {
		t.Fatal("expected consecutive doctor self-save to be rejected")
	}
	// Saving someone else works.
	if err := ProcessSave(state, docKey, NormalizeJID(players[3].JID)); err != nil {
		t.Fatalf("Night 2 save other failed: %v", err)
	}
	ProcessNightEnd(state)

	// Night 3: Doctor self-save allowed again.
	EnterNight(state)
	if err := ProcessSave(state, docKey, docKey); err != nil {
		t.Fatalf("Night 3 self-save should be allowed again: %v", err)
	}
}

func TestAccusedSitsOutVotingAndSkipDayMajority(t *testing.T) {
	state, players := makeFivePlayerGame(t)
	players[0].Role = models.RoleMafia
	players[1].Role = models.RoleDoctor
	players[2].Role = models.RolePolice
	players[3].Role = models.RoleVillager
	players[4].Role = models.RoleVillager

	// Day 1: Skip majority (3 of 5 alive)
	EnterDay(state)
	for i := 0; i < 2; i++ {
		votes, needed, reached, err := RegisterSkipVote(state, NormalizeJID(players[i].JID))
		if err != nil || reached || votes != i+1 || needed != 3 {
			t.Fatalf("skip vote %d = (%d/%d, reached=%v, err=%v)", i+1, votes, needed, reached, err)
		}
	}
	_, _, reached, err := RegisterSkipVote(state, NormalizeJID(players[2].JID))
	if err != nil || !reached {
		t.Fatalf("expected skip majority on 3rd vote, reached=%v err=%v", reached, err)
	}

	// Trial & Voting: seat #1 (Mafia) is on trial
	EnterDay(state)
	if _, err := EnterTrial(state, NormalizeJID(players[0].JID)); err != nil {
		t.Fatalf("EnterTrial: %v", err)
	}
	EnterVoting(state)

	// Accused cannot vote on their own verdict.
	if err := CastTrialVote(state, NormalizeJID(players[0].JID), false); err == nil {
		t.Fatal("expected accused to be barred from voting on own trial")
	}

	// Remaining 4 alive players vote (3 guilty, 1 not guilty)
	for _, idx := range []int{1, 2, 3} {
		if err := CastTrialVote(state, NormalizeJID(players[idx].JID), true); err != nil {
			t.Fatalf("vote %d failed: %v", idx, err)
		}
	}
	if AllTrialVotesReceived(state) {
		t.Fatal("should still wait for 4th eligible voter")
	}
	if err := CastTrialVote(state, NormalizeJID(players[4].JID), false); err != nil {
		t.Fatalf("vote 4 failed: %v", err)
	}
	if !AllTrialVotesReceived(state) {
		t.Fatal("all eligible voters voted, expected AllTrialVotesReceived = true")
	}

	outcome := ResolveTrialVote(state)
	if !outcome.Eliminated || outcome.Guilty != 3 || outcome.NotGuilty != 1 {
		t.Fatalf("unexpected outcome: %+v", outcome)
	}
	if w := CheckWin(state); w != WinnerVillage {
		t.Fatalf("winner = %q, want %q", w, WinnerVillage)
	}
}

func TestSeatTargetResolutionAndLeaveHostTransfer(t *testing.T) {
	state, players := makeFivePlayerGame(t)

	// Seat #2 resolves to Priya even though phone digits might match others.
	got, err := state.ResolveTarget("2", nil, true)
	if err != nil || got != players[1] {
		t.Fatalf("ResolveTarget('2') = (%v, %v), want Priya", got, err)
	}

	// Host leaves lobby -> host transfers to Priya and seats renumber 1..4.
	removed, newHost, empty, err := state.RemovePlayer(players[0].JID)
	if err != nil || removed != players[0] || newHost != players[1] || empty {
		t.Fatalf("RemovePlayer host = (%v, %v, empty=%v, err=%v)", removed, newHost, empty, err)
	}
	if state.HostKey() != NormalizeJID(players[1].JID) {
		t.Fatalf("HostKey did not transfer to Priya")
	}
	if players[1].Seat != 1 || players[4].Seat != 4 {
		t.Fatalf("seats did not renumber cleanly: Priya=%d Kabir=%d", players[1].Seat, players[4].Seat)
	}
}
