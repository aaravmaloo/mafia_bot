package commands

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"mafia-bot/game"
	"mafia-bot/models"
	"mafia-bot/ui"
)

const phaseWarnBefore = 15 * time.Second

func (r *Router) routeKill(ctx context.Context, msg InboundMessage, args string) {
	state, player := r.lookupPlayerGame(msg)
	if state == nil || player == nil {
		return
	}
	if state.Phase() != models.PhaseNight {
		r.replyError(ctx, msg, "Kills only work during the night phase.")
		return
	}
	if !player.Alive {
		r.replyError(ctx, msg, "Dead players can't act.")
		return
	}
	if player.Role != models.RoleMafia {
		r.replyError(ctx, msg, fmt.Sprintf("Only Mafia can use %s.", formatCommand(r.cfg.Prefix, "kill")))
		return
	}

	target, err := state.ResolveTarget(args, msg.Mentions, true)
	if err != nil {
		r.replyError(ctx, msg, err.Error()+targetHelp(state, player))
		return
	}
	if target.Role == models.RoleMafia {
		r.replyError(ctx, msg, "Mafia can't target their own team.")
		return
	}

	if err = r.service.SubmitKill(ctx, state, player, target); err != nil {
		r.replyError(ctx, msg, err.Error())
	}
}

func (r *Router) routeSave(ctx context.Context, msg InboundMessage, args string) {
	state, player := r.lookupPlayerGame(msg)
	if state == nil || player == nil {
		return
	}
	if state.Phase() != models.PhaseNight {
		r.replyError(ctx, msg, "Saves only work during the night phase.")
		return
	}
	if !player.Alive {
		r.replyError(ctx, msg, "Dead players can't act.")
		return
	}
	if player.Role != models.RoleDoctor {
		r.replyError(ctx, msg, fmt.Sprintf("Only the Doctor can use %s.", formatCommand(r.cfg.Prefix, "save")))
		return
	}

	target, err := state.ResolveTarget(args, msg.Mentions, true)
	if err != nil {
		r.replyError(ctx, msg, err.Error()+targetHelp(state, player))
		return
	}

	if err = r.service.SubmitSave(ctx, state, player, target); err != nil {
		r.replyError(ctx, msg, err.Error())
	}
}

func (r *Router) routeInvestigate(ctx context.Context, msg InboundMessage, args string) {
	state, player := r.lookupPlayerGame(msg)
	if state == nil || player == nil {
		return
	}
	if state.Phase() != models.PhaseNight {
		r.replyError(ctx, msg, "Investigations only work during the night phase.")
		return
	}
	if !player.Alive {
		r.replyError(ctx, msg, "Dead players can't act.")
		return
	}
	if player.Role != models.RolePolice {
		r.replyError(ctx, msg, fmt.Sprintf("Only Police can use %s.", formatCommand(r.cfg.Prefix, "investigate")))
		return
	}

	target, err := state.ResolveTarget(args, msg.Mentions, true)
	if err != nil {
		r.replyError(ctx, msg, err.Error()+targetHelp(state, player))
		return
	}

	if err = r.service.SubmitInvestigation(ctx, state, player, target); err != nil {
		r.replyError(ctx, msg, err.Error())
	}
}

func (r *Router) routeNominate(ctx context.Context, msg InboundMessage, args string) {
	if !msg.IsGroup {
		return
	}

	state, player := r.lookupPlayerGame(msg)
	if state == nil {
		return
	}
	if player == nil {
		r.replyError(ctx, msg, "You aren't part of this game.")
		return
	}
	if state.Phase() != models.PhaseDay {
		r.replyError(ctx, msg, "Nominations only happen during the day.")
		return
	}
	if !player.Alive {
		r.replyError(ctx, msg, "Dead players can't nominate anyone.")
		return
	}

	// No args (e.g., player tapped the "🎯 Nominate" button on the Day card) -> open Suspect Carousel!
	if strings.TrimSpace(args) == "" && len(msg.Mentions) == 0 {
		title, body, footer, cards := r.service.buildSuspectCarousel(ctx, state)
		_ = r.service.messenger.SendGroupCarousel(ctx, state.Game.GroupJID, title, body, footer, cards)
		return
	}

	target, err := state.ResolveTarget(args, msg.Mentions, true)
	if err != nil {
		r.replyError(ctx, msg, err.Error()+aliveSeatHelp(state))
		return
	}
	if target.JID.ToNonAD() == player.JID.ToNonAD() {
		r.replyError(ctx, msg, "You can't nominate yourself.")
		return
	}

	if err = r.service.SubmitNomination(ctx, state, player, target); err != nil {
		r.replyError(ctx, msg, err.Error())
	}
}

func (r *Router) routeSkip(ctx context.Context, msg InboundMessage) {
	if !msg.IsGroup {
		return
	}

	state, player := r.lookupPlayerGame(msg)
	if state == nil {
		return
	}
	if player == nil {
		r.replyError(ctx, msg, "You aren't part of this game.")
		return
	}
	if state.Phase() != models.PhaseDay {
		r.replyError(ctx, msg, "Skip votes only happen during the day.")
		return
	}
	if !player.Alive {
		r.replyError(ctx, msg, "Dead players can't vote to skip.")
		return
	}

	if err := r.service.SubmitSkipVote(ctx, state, player); err != nil {
		r.replyError(ctx, msg, err.Error())
	}
}

func (r *Router) routeDoneDefending(ctx context.Context, msg InboundMessage) {
	state, player := r.lookupPlayerGame(msg)
	if state == nil {
		return
	}
	if state.Phase() != models.PhaseTrial {
		r.replyError(ctx, msg, "Nobody is on trial right now.")
		return
	}

	isAccused := player != nil && game.NormalizeJID(player.JID) == state.GetTrialTarget()
	if !isAccused && !r.isHost(state, msg) {
		r.replyError(ctx, msg, "Only the player on trial (or the Host) can end defense early.")
		return
	}

	r.service.finishTrial(context.Background(), state.GroupKey())
}

func (r *Router) routeVerdict(ctx context.Context, msg InboundMessage, guilty bool) {
	if !msg.IsGroup {
		return
	}

	state, player := r.lookupPlayerGame(msg)
	if state == nil {
		return
	}
	if player == nil {
		r.replyError(ctx, msg, "You aren't part of this game.")
		return
	}
	if state.Phase() != models.PhaseVoting {
		r.replyError(ctx, msg, "Verdict votes only happen during the voting phase.")
		return
	}
	if !player.Alive {
		r.replyError(ctx, msg, "Dead players can't vote.")
		return
	}

	if err := r.service.SubmitVerdict(ctx, state, player, guilty); err != nil {
		r.replyError(ctx, msg, err.Error())
	}
}

func (s *Service) SubmitKill(ctx context.Context, state *game.GameState, actor, target *models.Player) error {
	if err := game.ProcessKill(state, game.NormalizeJID(actor.JID), game.NormalizeJID(target.JID)); err != nil {
		return err
	}
	log.Printf("night action group=%s actor=%s role=%s action=kill target=%s", state.Game.GroupJID, actor.Name, actor.Role, target.Name)
	if !actor.IsBot {
		if err := s.messenger.SendDM(ctx, actor.JID, fmt.Sprintf("🔪 Kill locked on #%d %s.", target.Seat, target.Name)); err != nil {
			return err
		}
	}
	if game.AllNightActionsReceived(state) {
		s.finishNight(context.Background(), state.GroupKey())
	}
	return nil
}

func (s *Service) SubmitSave(ctx context.Context, state *game.GameState, actor, target *models.Player) error {
	if err := game.ProcessSave(state, game.NormalizeJID(actor.JID), game.NormalizeJID(target.JID)); err != nil {
		return err
	}
	log.Printf("night action group=%s actor=%s role=%s action=save target=%s", state.Game.GroupJID, actor.Name, actor.Role, target.Name)
	if !actor.IsBot {
		if err := s.messenger.SendDM(ctx, actor.JID, fmt.Sprintf("💊 Protection locked on #%d %s.", target.Seat, target.Name)); err != nil {
			return err
		}
	}
	if game.AllNightActionsReceived(state) {
		s.finishNight(context.Background(), state.GroupKey())
	}
	return nil
}

func (s *Service) SubmitInvestigation(ctx context.Context, state *game.GameState, actor, target *models.Player) error {
	checked, role, err := game.ProcessInvestigate(state, game.NormalizeJID(actor.JID), game.NormalizeJID(target.JID))
	if err != nil {
		return err
	}
	log.Printf("night action group=%s actor=%s role=%s action=investigate target=%s result=%s", state.Game.GroupJID, actor.Name, actor.Role, checked.Name, role)
	if !actor.IsBot {
		result := game.InvestigationResult(role)
		card := ui.Card{
			Title:  "Investigation Result",
			Body:   fmt.Sprintf("🔍 *#%d %s* is *%s*", checked.Seat, checked.Name, result),
			Footer: fmt.Sprintf("Night %d · Police Report", state.CurrentRound()),
			Image:  s.uploadSeatArt(ctx, checked.Seat, checked.Name, result, "POLICE REPORT", true),
		}
		if err = s.messenger.SendDMCard(ctx, actor.JID, card); err != nil {
			return err
		}
	}
	if game.AllNightActionsReceived(state) {
		s.finishNight(context.Background(), state.GroupKey())
	}
	return nil
}

func (s *Service) SubmitNomination(ctx context.Context, state *game.GameState, actor, target *models.Player) error {
	if err := game.RegisterNomination(state, game.NormalizeJID(actor.JID), game.NormalizeJID(target.JID)); err != nil {
		return err
	}
	log.Printf("nomination group=%s actor=%s target=%s", state.Game.GroupJID, actor.Name, target.Name)

	tallies := state.NominationTallyList()
	leadLine := ""
	if len(tallies) > 0 {
		leadLine = fmt.Sprintf(" · Leading: *%s* (%d)", tallies[0].Target.Name, tallies[0].Count)
	}
	if err := s.messenger.SendGroup(ctx, state.Game.GroupJID, fmt.Sprintf("👉 *%s* nominated *#%d %s*%s", actor.Name, target.Seat, target.Name, leadLine)); err != nil {
		return err
	}

	if state.AllAliveNominated() {
		s.finishDay(context.Background(), state.GroupKey())
		return nil
	}

	if state.BeginNominationWindow() {
		log.Printf("nomination window opened group=%s duration=%s", state.Game.GroupJID, s.cfg.NominationDuration)
		_ = s.messenger.SendGroup(ctx, state.Game.GroupJID, fmt.Sprintf("⏳ Nomination window open for *%s* (advances early if everyone nominates).", formatShortDuration(s.cfg.NominationDuration)))
		s.armTimer(state, models.PhaseDay, s.cfg.NominationDuration)
	}

	return nil
}

func (s *Service) SubmitSkipVote(ctx context.Context, state *game.GameState, actor *models.Player) error {
	votes, needed, reached, err := game.RegisterSkipVote(state, game.NormalizeJID(actor.JID))
	if err != nil {
		return err
	}
	log.Printf("skip vote group=%s actor=%s votes=%d needed=%d", state.Game.GroupJID, actor.Name, votes, needed)

	if err := s.messenger.SendGroup(ctx, state.Game.GroupJID, fmt.Sprintf("⏭️ *%s* voted to skip Day %d (*%d/%d* needed).", actor.Name, state.CurrentRound(), votes, needed)); err != nil {
		return err
	}

	if reached {
		s.finishDaySkip(context.Background(), state.GroupKey())
	}
	return nil
}

func (s *Service) SubmitVerdict(ctx context.Context, state *game.GameState, actor *models.Player, guilty bool) error {
	if err := game.CastTrialVote(state, game.NormalizeJID(actor.JID), guilty); err != nil {
		return err
	}
	log.Printf("trial vote group=%s voter=%s guilty=%t", state.Game.GroupJID, actor.Name, guilty)

	gCount, ngCount, eligible, voted := state.TrialTally()
	badge := "🟢 Not Guilty"
	if guilty {
		badge = "🔴 Guilty"
	}
	_ = s.messenger.SendGroup(ctx, state.Game.GroupJID, fmt.Sprintf("🗳️ *%s* voted %s — 🔴 %d · 🟢 %d (%d/%d voted)", actor.Name, badge, gCount, ngCount, voted, eligible))

	if game.AllTrialVotesReceived(state) {
		s.finishVoting(context.Background(), state.GroupKey())
	}
	return nil
}

func (s *Service) startNightLocked(ctx context.Context, state *game.GameState) error {
	game.CancelTimer(state)
	round := game.EnterNight(state)
	log.Printf("phase start group=%s phase=%s round=%d duration=%s", state.Game.GroupJID, models.PhaseNight, round, s.cfg.NightDuration)

	if err := s.messenger.SendGroupCard(ctx, state.Game.GroupJID, s.buildNightGroupCard(ctx, state, round)); err != nil {
		return err
	}

	for _, player := range state.AlivePlayers() {
		if player.IsBot {
			continue
		}
		if player.Role == models.RoleVillager {
			_ = s.messenger.SendDMCard(ctx, player.JID, s.buildVillagerSleepCard(ctx, round))
			continue
		}
		title, body, footer, cards := s.buildNightActionCarousel(ctx, state, player, round)
		if len(cards) > 0 {
			_ = s.messenger.SendDMCarousel(ctx, player.JID, title, body, footer, cards)
		}
	}

	s.armTimer(state, models.PhaseNight, s.cfg.NightDuration)
	s.queueBotActions(state, models.PhaseNight)
	return nil
}

func (s *Service) startDayLocked(ctx context.Context, state *game.GameState, morningSummary string) error {
	game.CancelTimer(state)
	round := game.EnterDay(state)
	log.Printf("phase start group=%s phase=%s round=%d duration=%s", state.Game.GroupJID, models.PhaseDay, round, s.cfg.DayDuration)

	card := s.buildDayCard(ctx, state, round, morningSummary)
	if err := s.messenger.SendGroupCard(ctx, state.Game.GroupJID, card); err != nil {
		return err
	}

	s.armTimer(state, models.PhaseDay, s.cfg.DayDuration)
	s.queueBotActions(state, models.PhaseDay)
	return nil
}

func (s *Service) startTrialLocked(ctx context.Context, state *game.GameState, targetKey string) error {
	game.CancelTimer(state)
	target, err := game.EnterTrial(state, targetKey)
	if err != nil {
		return err
	}
	round := state.CurrentRound()
	log.Printf("phase start group=%s phase=%s round=%d target=%s duration=%s", state.Game.GroupJID, models.PhaseTrial, round, target.Name, s.cfg.TrialDuration)

	if err := s.messenger.SendGroupCard(ctx, state.Game.GroupJID, s.buildTrialCard(ctx, target, round, false)); err != nil {
		return err
	}
	if !target.IsBot {
		_ = s.messenger.SendDMCard(ctx, target.JID, s.buildTrialCard(ctx, target, round, true))
	}

	s.armTimer(state, models.PhaseTrial, s.cfg.TrialDuration)
	s.queueBotActions(state, models.PhaseTrial)
	return nil
}

func (s *Service) startVotingLocked(ctx context.Context, state *game.GameState) error {
	game.CancelTimer(state)
	target := game.EnterVoting(state)
	if target == nil {
		return s.startNightLocked(ctx, state)
	}
	log.Printf("phase start group=%s phase=%s target=%s duration=%s", state.Game.GroupJID, models.PhaseVoting, target.Name, s.cfg.VotingDuration)

	if err := s.messenger.SendGroupCard(ctx, state.Game.GroupJID, s.buildVotingCard(ctx, state, target)); err != nil {
		return err
	}

	s.armTimer(state, models.PhaseVoting, s.cfg.VotingDuration)
	s.queueBotActions(state, models.PhaseVoting)
	return nil
}

func (s *Service) armTimer(state *game.GameState, phase models.Phase, duration time.Duration) {
	groupKey := state.GroupKey()
	groupJID := state.Game.GroupJID

	var onWarn func()
	if duration >= 45*time.Second {
		onWarn = func() {
			if current := s.games.GetByKey(groupKey); current != nil && current.Phase() == phase {
				_ = s.messenger.SendGroup(context.Background(), groupJID, fmt.Sprintf("⏳ 15 seconds left in %s!", strings.ToLower(string(phase))))
			}
		}
	}

	switch phase {
	case models.PhaseNight:
		game.StartTimerWithWarning(state, duration, phaseWarnBefore, onWarn, func() {
			s.finishNight(context.Background(), groupKey)
		})
	case models.PhaseDay:
		game.StartTimerWithWarning(state, duration, phaseWarnBefore, onWarn, func() {
			s.finishDay(context.Background(), groupKey)
		})
	case models.PhaseTrial:
		game.StartTimerWithWarning(state, duration, phaseWarnBefore, onWarn, func() {
			s.finishTrial(context.Background(), groupKey)
		})
	case models.PhaseVoting:
		game.StartTimerWithWarning(state, duration, phaseWarnBefore, onWarn, func() {
			s.finishVoting(context.Background(), groupKey)
		})
	}
}

func (s *Service) finishNight(ctx context.Context, groupKey string) {
	state := s.games.GetByKey(groupKey)
	if state == nil {
		return
	}
	state.LockTransition()
	defer state.UnlockTransition()

	if state.Phase() != models.PhaseNight {
		return
	}

	resolution := game.ProcessNightEnd(state)
	if resolution.Target != nil {
		log.Printf("night resolved group=%s target=%s saved=%t eliminated=%t votes=%v", state.Game.GroupJID, resolution.Target.Name, resolution.Saved, resolution.Eliminated != nil, resolution.VoteSummary)
	} else {
		log.Printf("night resolved group=%s no target votes=%v", state.Game.GroupJID, resolution.VoteSummary)
	}

	if resolution.Saved && resolution.SuccessfulSaveOn != nil {
		if !resolution.SuccessfulSaveOn.IsBot {
			_ = s.messenger.SendDM(ctx, resolution.SuccessfulSaveOn.JID, "💊 You were attacked last night, but the Doctor saved you!")
		}
		if resolution.SavedBy != nil && !resolution.SavedBy.IsBot {
			_ = s.messenger.SendDM(ctx, resolution.SavedBy.JID, fmt.Sprintf("💊 Your save on %s worked!", resolution.SuccessfulSaveOn.Name))
		}
	}

	summary := game.NightSummaryText(resolution)
	if resolution.Eliminated != nil {
		if winner := game.CheckWin(state); winner != game.WinnerNone {
			log.Printf("win condition reached after night group=%s winner=%s", state.Game.GroupJID, winner)
			_ = s.messenger.SendGroup(ctx, state.Game.GroupJID, summary)
			s.endGameLocked(ctx, state, winner)
			return
		}
	}

	_ = s.startDayLocked(ctx, state, summary)
}

func (s *Service) finishDaySkip(ctx context.Context, groupKey string) {
	state := s.games.GetByKey(groupKey)
	if state == nil {
		return
	}
	state.LockTransition()
	defer state.UnlockTransition()

	if state.Phase() != models.PhaseDay {
		return
	}
	log.Printf("day skipped by majority group=%s", state.Game.GroupJID)
	_ = s.messenger.SendGroup(ctx, state.Game.GroupJID, fmt.Sprintf("🌙 Village voted to skip Day %d. Night falls...", state.CurrentRound()))
	_ = s.startNightLocked(ctx, state)
}

func (s *Service) finishDay(ctx context.Context, groupKey string) {
	state := s.games.GetByKey(groupKey)
	if state == nil {
		return
	}
	state.LockTransition()
	defer state.UnlockTransition()

	if state.Phase() != models.PhaseDay {
		return
	}

	leader := game.NominationLeader(state)
	if leader == nil {
		log.Printf("day ended group=%s without trial", state.Game.GroupJID)
		_ = s.messenger.SendGroup(ctx, state.Game.GroupJID, "🌙 Day ended with no nominations. Night falls again.")
		_ = s.startNightLocked(ctx, state)
		return
	}

	log.Printf("trial selected group=%s target=%s", state.Game.GroupJID, leader.Name)
	_ = s.startTrialLocked(ctx, state, game.NormalizeJID(leader.JID))
}

func (s *Service) finishTrial(ctx context.Context, groupKey string) {
	state := s.games.GetByKey(groupKey)
	if state == nil {
		return
	}
	state.LockTransition()
	defer state.UnlockTransition()

	if state.Phase() != models.PhaseTrial {
		return
	}

	_ = s.startVotingLocked(ctx, state)
}

func (s *Service) finishVoting(ctx context.Context, groupKey string) {
	state := s.games.GetByKey(groupKey)
	if state == nil {
		return
	}
	state.LockTransition()
	defer state.UnlockTransition()

	if state.Phase() != models.PhaseVoting {
		return
	}

	outcome := game.ResolveTrialVote(state)
	switch {
	case outcome.Target == nil:
		_ = s.startNightLocked(ctx, state)
	case outcome.Eliminated:
		log.Printf("trial result group=%s target=%s guilty=%d not_guilty=%d eliminated=true role=%s", state.Game.GroupJID, outcome.Target.Name, outcome.Guilty, outcome.NotGuilty, outcome.Target.Role)
		_ = s.messenger.SendGroup(ctx, state.Game.GroupJID, fmt.Sprintf("⚖️ *%s* was found *Guilty* (%d–%d) and eliminated. They were %s *%s*.",
			outcome.Target.Name, outcome.Guilty, outcome.NotGuilty, game.RoleEmoji(outcome.Target.Role), outcome.Target.Role))
		if winner := game.CheckWin(state); winner != game.WinnerNone {
			log.Printf("win condition reached after trial group=%s winner=%s", state.Game.GroupJID, winner)
			s.endGameLocked(ctx, state, winner)
			return
		}
		_ = s.startNightLocked(ctx, state)
	default:
		log.Printf("trial result group=%s target=%s guilty=%d not_guilty=%d eliminated=false", state.Game.GroupJID, outcome.Target.Name, outcome.Guilty, outcome.NotGuilty)
		_ = s.messenger.SendGroup(ctx, state.Game.GroupJID, fmt.Sprintf("⚖️ *%s* was acquitted (%d Guilty · %d Not Guilty). Night falls again.",
			outcome.Target.Name, outcome.Guilty, outcome.NotGuilty))
		_ = s.startNightLocked(ctx, state)
	}
}

func (s *Service) endGameLocked(ctx context.Context, state *game.GameState, winner string) {
	game.CancelTimer(state)
	game.EnterEnded(state)
	log.Printf("game over group=%s winner=%s", state.Game.GroupJID, winner)

	outcomeText := fmt.Sprintf("%s win!", game.WinnerLabel(winner))
	summaryCard, revealCards := s.buildGameOverCards(ctx, state, winner, outcomeText)
	_ = s.messenger.SendGroupCard(ctx, state.Game.GroupJID, summaryCard)
	if len(revealCards) >= 2 {
		_ = s.messenger.SendGroupCarousel(ctx, state.Game.GroupJID, "Final Role Reveal", "Swipe to inspect every player's role.", "Mafia for WhatsApp", revealCards)
	}
	s.games.Delete(state.Game.GroupJID)
}

func targetHelp(state *game.GameState, actor *models.Player) string {
	if state == nil || actor == nil {
		return ""
	}
	names := state.AvailableTargetNames(actor)
	if len(names) == 0 {
		return ""
	}
	return "\nAvailable targets: " + strings.Join(names, ", ")
}

func aliveSeatHelp(state *game.GameState) string {
	if state == nil {
		return ""
	}
	alive := state.AlivePlayers()
	if len(alive) == 0 {
		return ""
	}
	names := make([]string, 0, len(alive))
	for _, p := range alive {
		names = append(names, fmt.Sprintf("#%d %s", p.Seat, p.Name))
	}
	return "\nAlive players: " + strings.Join(names, ", ")
}
