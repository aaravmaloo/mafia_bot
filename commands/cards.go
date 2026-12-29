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

	"go.mau.fi/whatsmeow/proto/waE2E"
)

func (s *Service) uploadBanner(ctx context.Context, kind ui.BannerKind, title, subtitle, badge string) *waE2E.ImageMessage {
	raw, err := ui.RenderBannerPNG(kind, title, subtitle, badge)
	if err != nil {
		log.Printf("render banner %s failed: %v", kind, err)
		return nil
	}
	cacheKey := fmt.Sprintf("banner:%s:%s:%s:%s", kind, title, subtitle, badge)
	img, err := s.messenger.UploadPNG(ctx, cacheKey, raw)
	if err != nil {
		log.Printf("upload banner %s failed (continuing without image): %v", kind, err)
		return nil
	}
	return img
}

func (s *Service) uploadRoleArt(ctx context.Context, role models.Role) *waE2E.ImageMessage {
	raw, err := ui.RenderRolePNG(role)
	if err != nil {
		log.Printf("render role %s failed: %v", role, err)
		return nil
	}
	img, err := s.messenger.UploadPNG(ctx, "role:"+string(role), raw)
	if err != nil {
		log.Printf("upload role %s failed (continuing without image): %v", role, err)
		return nil
	}
	return img
}

func (s *Service) uploadSeatArt(ctx context.Context, seat int, name, subtitle, badge string, alive bool) *waE2E.ImageMessage {
	raw, err := ui.RenderSeatPNG(seat, name, subtitle, badge, alive)
	if err != nil {
		log.Printf("render seat %d failed: %v", seat, err)
		return nil
	}
	cacheKey := fmt.Sprintf("seat:%d:%s:%s:%s:%t", seat, name, subtitle, badge, alive)
	img, err := s.messenger.UploadPNG(ctx, cacheKey, raw)
	if err != nil {
		log.Printf("upload seat %d failed (continuing without image): %v", seat, err)
		return nil
	}
	return img
}

func (s *Service) buildHelpCard(ctx context.Context) ui.Card {
	p := s.cfg.Prefix
	body := strings.Join([]string{
		fmt.Sprintf("*%sstartgame* — Open a lobby (you auto-join as Host)", p),
		fmt.Sprintf("*%sjoin* / *%sleave* — Take or leave a seat", p, p),
		fmt.Sprintf("*%sbegin* — Deal roles & start Night 1 (min %d players)", p, s.cfg.MinPlayers),
		fmt.Sprintf("*%snominate* / *%sskip* — Accuse a suspect or skip the day", p, p),
		fmt.Sprintf("*%sdone* — Finish trial defense early", p),
		fmt.Sprintf("*%sguilty* / *%snotguilty* — Cast your trial verdict", p, p),
		fmt.Sprintf("*%sroles* / *%sstatus* / *%sbots* — Role guide, live roster, bot seats", p, p, p),
	}, "\n")

	return ui.Card{
		Title:  "Mafia Help",
		Body:   body,
		Footer: "5-Player Setup: 1 Mafia · 1 Doctor · 1 Police · 2 Villagers",
		Image:  s.uploadBanner(ctx, ui.BannerHelp, "MAFIA GAME", "5-Player Interactive Edition", "HOW TO PLAY"),
		Buttons: []ui.Button{
			ui.QuickReplyButton("🎭 Start Lobby", formatCommand(p, "startgame")),
			ui.QuickReplyButton("📖 Role Guide", formatCommand(p, "roles")),
			ui.QuickReplyButton("📋 Status", formatCommand(p, "status")),
		},
	}
}

func (s *Service) buildRoleGuideCarousel(ctx context.Context) (string, string, string, []ui.Card) {
	p := s.cfg.Prefix
	roles := game.AllRoles()
	cards := make([]ui.Card, 0, len(roles))
	for _, role := range roles {
		actionHint := "Vote in the group during Day & Trial"
		switch role {
		case models.RoleMafia:
			actionHint = fmt.Sprintf("Night DM: %skill <seat>", p)
		case models.RoleDoctor:
			actionHint = fmt.Sprintf("Night DM: %ssave <seat>", p)
		case models.RolePolice:
			actionHint = fmt.Sprintf("Night DM: %sinvestigate <seat>", p)
		}

		cards = append(cards, ui.Card{
			Title:  fmt.Sprintf("%s %s", game.RoleEmoji(role), role),
			Body:   fmt.Sprintf("%s\n\n_%s_", game.RoleDescription(role), actionHint),
			Footer: "Mafia Role Guide",
			Image:  s.uploadRoleArt(ctx, role),
			Buttons: []ui.Button{
				ui.QuickReplyButton("🎭 Start Lobby", formatCommand(p, "startgame")),
			},
		})
	}
	return "Role Guide", "Swipe through all 4 roles in a 5-player game (1 Mafia · 1 Doctor · 1 Police · 2 Villagers).", "Mafia for WhatsApp", cards
}

func (s *Service) buildLobbyCard(ctx context.Context, state *game.GameState, headline string) ui.Card {
	p := s.cfg.Prefix
	players := state.JoinedPlayers()
	hostKey := state.HostKey()

	seatLines := make([]string, 0, len(players))
	for _, pl := range players {
		tags := ""
		if game.NormalizeJID(pl.JID) == hostKey {
			tags += " 👑"
		}
		if pl.IsBot {
			tags += " 🤖"
		}
		seatLines = append(seatLines, fmt.Sprintf("#%d %s%s", pl.Seat, pl.Name, tags))
	}

	botsLabel := "OFF"
	if state.BotsEnabled() {
		botsLabel = "ON (auto-fill on begin)"
	}

	var sections []string
	if strings.TrimSpace(headline) != "" {
		sections = append(sections, headline)
	}
	sections = append(sections, fmt.Sprintf("*Seated (%d/%d min):*\n%s", len(players), s.cfg.MinPlayers, strings.Join(seatLines, "\n")))
	sections = append(sections, fmt.Sprintf("Bot seats: *%s* (`%sbots`)", botsLabel, p))

	subtitle := fmt.Sprintf("%d/%d players seated", len(players), s.cfg.MinPlayers)
	return ui.Card{
		Title:  "Mafia Lobby",
		Body:   strings.Join(sections, "\n\n"),
		Footer: fmt.Sprintf("Host starts with %sbegin · 5p = 1 Mafia, 1 Doctor, 1 Police, 2 Villagers", p),
		Image:  s.uploadBanner(ctx, ui.BannerLobby, "MAFIA LOBBY", subtitle, "RECRUITING"),
		Buttons: []ui.Button{
			ui.QuickReplyButton("✅ Join", formatCommand(p, "join")),
			ui.QuickReplyButton("🚪 Leave", formatCommand(p, "leave")),
			ui.QuickReplyButton("🚀 Begin", formatCommand(p, "begin")),
		},
	}
}

func (s *Service) buildRoleRevealCard(ctx context.Context, state *game.GameState, player *models.Player) ui.Card {
	p := s.cfg.Prefix
	lines := []string{
		fmt.Sprintf("You are *%s %s* (Seat #%d).", game.RoleEmoji(player.Role), player.Role, player.Seat),
		game.RoleDescription(player.Role),
	}
	if player.Role == models.RoleMafia {
		team := state.TeamNames(models.RoleMafia)
		lines = append(lines, fmt.Sprintf("*Your Mafia team:* %s", game.MafiaTeamLine(player.Name, team)))
	}
	lines = append(lines, "_Keep this DM secret!_")

	return ui.Card{
		Title:  fmt.Sprintf("Your Role: %s", player.Role),
		Body:   strings.Join(lines, "\n\n"),
		Footer: fmt.Sprintf("Seat #%d · %s", player.Seat, player.Name),
		Image:  s.uploadRoleArt(ctx, player.Role),
		Buttons: []ui.Button{
			ui.QuickReplyButton("📖 Role Guide", formatCommand(p, "roles")),
		},
	}
}

func (s *Service) buildNightGroupCard(ctx context.Context, state *game.GameState, round int) ui.Card {
	p := s.cfg.Prefix
	aliveCount := state.AliveCount()
	return ui.Card{
		Title: fmt.Sprintf("Night %d", round),
		Body: strings.Join([]string{
			"🌙 Darkness falls over the village.",
			"Keep the group quiet — Mafia, Doctor, and Police check your DMs to act.",
			fmt.Sprintf("Alive players: *%d* · Timer: *%s*", aliveCount, formatShortDuration(s.cfg.NightDuration)),
		}, "\n\n"),
		Footer: "Night resolves automatically once all roles lock in",
		Image:  s.uploadBanner(ctx, ui.BannerNight, fmt.Sprintf("NIGHT %d", round), "Check your DMs to act", "NIGHT PHASE"),
		Buttons: []ui.Button{
			ui.QuickReplyButton("📋 Status", formatCommand(p, "status")),
			ui.QuickReplyButton("📖 Role Guide", formatCommand(p, "roles")),
		},
	}
}

func (s *Service) buildNightActionCarousel(ctx context.Context, state *game.GameState, actor *models.Player, round int) (string, string, string, []ui.Card) {
	p := s.cfg.Prefix
	targets := state.EligibleNightTargets(actor)
	if len(targets) == 0 {
		return "", "", "", nil
	}

	var (
		title      string
		body       string
		verb       string
		cmdName    string
		emoji      string
		cardSub    string
	)
	switch actor.Role {
	case models.RoleMafia:
		title = fmt.Sprintf("Night %d · Choose Target", round)
		body = "Swipe and tap the player you want to eliminate tonight."
		verb = "Kill"
		cmdName = "kill"
		emoji = "🔪"
		cardSub = "Tap to mark for elimination"
	case models.RoleDoctor:
		title = fmt.Sprintf("Night %d · Choose Protection", round)
		body = "Swipe and tap the player you want to protect tonight."
		if len(targets) < state.AliveCount() {
			body += "\n_(Self-save is on cooldown tonight.)_"
		}
		verb = "Save"
		cmdName = "save"
		emoji = "💊"
		cardSub = "Tap to shield tonight"
	case models.RolePolice:
		title = fmt.Sprintf("Night %d · Investigate", round)
		body = "Swipe and tap one suspect to reveal whether they are Mafia or Innocent."
		verb = "Check"
		cmdName = "investigate"
		emoji = "🔍"
		cardSub = "Tap to investigate"
	default:
		return "", "", "", nil
	}

	cards := make([]ui.Card, 0, len(targets))
	for _, target := range targets {
		selfNote := ""
		if target.Seat == actor.Seat {
			selfNote = " (You)"
		}
		cards = append(cards, ui.Card{
			Title:  fmt.Sprintf("#%d %s%s", target.Seat, target.Name, selfNote),
			Body:   fmt.Sprintf("Seat #%d · Alive\n%s", target.Seat, cardSub),
			Footer: fmt.Sprintf("Night %d · %s", round, actor.Role),
			Image:  s.uploadSeatArt(ctx, target.Seat, target.Name, cardSub, fmt.Sprintf("SEAT #%d · ALIVE", target.Seat), true),
			Buttons: []ui.Button{
				ui.QuickReplyButton(fmt.Sprintf("%s %s %s", emoji, verb, shortButtonName(target.Name)), fmt.Sprintf("%s %d", formatCommand(p, cmdName), target.Seat)),
			},
		})
	}

	return title, body, fmt.Sprintf("Night %d · %s", round, actor.Role), cards
}

func (s *Service) buildVillagerSleepCard(ctx context.Context, round int) ui.Card {
	return ui.Card{
		Title:  fmt.Sprintf("Night %d", round),
		Body:   "😴 You're a Villager — sleep tight while the night roles act. Watch who gets nervous in the morning!",
		Footer: "No night action required",
		Image:  s.uploadBanner(ctx, ui.BannerNight, fmt.Sprintf("NIGHT %d", round), "Sleep tight, Villager", "RESTING"),
	}
}

func (s *Service) buildDayCard(ctx context.Context, state *game.GameState, round int, morningSummary string) ui.Card {
	p := s.cfg.Prefix
	alive := state.AlivePlayers()
	roster := make([]string, 0, len(alive))
	for _, pl := range alive {
		roster = append(roster, fmt.Sprintf("#%d %s", pl.Seat, pl.Name))
	}
	_, neededSkip := state.SkipVoteStatus()

	body := strings.Join([]string{
		morningSummary,
		fmt.Sprintf("*Alive (%d):* %s", len(alive), strings.Join(roster, " · ")),
		fmt.Sprintf("Debate and tap *Nominate* to put someone on trial, or *Skip Day* (%d votes needed).", neededSkip),
	}, "\n\n")

	return ui.Card{
		Title:  fmt.Sprintf("Day %d", round),
		Body:   body,
		Footer: fmt.Sprintf("Timer: %s · Tap Nominate to open the suspect carousel", formatShortDuration(s.cfg.DayDuration)),
		Image:  s.uploadBanner(ctx, ui.BannerDay, fmt.Sprintf("DAY %d", round), fmt.Sprintf("%d players alive — find the Mafia", len(alive)), "DISCUSSION"),
		Buttons: []ui.Button{
			ui.QuickReplyButton("🎯 Nominate", formatCommand(p, "nominate")),
			ui.QuickReplyButton("⏭️ Skip Day", formatCommand(p, "skip")),
			ui.QuickReplyButton("📋 Status", formatCommand(p, "status")),
		},
	}
}

func (s *Service) buildSuspectCarousel(ctx context.Context, state *game.GameState) (string, string, string, []ui.Card) {
	p := s.cfg.Prefix
	alive := state.AlivePlayers()
	tallies := state.NominationTallyList()
	countBySeat := make(map[int]int, len(tallies))
	for _, t := range tallies {
		countBySeat[t.Target.Seat] = t.Count
	}

	cards := make([]ui.Card, 0, len(alive))
	for _, target := range alive {
		votes := countBySeat[target.Seat]
		sub := "Tap to nominate for trial"
		badge := fmt.Sprintf("SEAT #%d · ALIVE", target.Seat)
		if votes > 0 {
			sub = fmt.Sprintf("%d nomination(s) so far", votes)
			badge = fmt.Sprintf("SEAT #%d · %d VOTES", target.Seat, votes)
		}
		cards = append(cards, ui.Card{
			Title:  fmt.Sprintf("#%d %s", target.Seat, target.Name),
			Body:   sub,
			Footer: fmt.Sprintf("Day %d Nominations", state.CurrentRound()),
			Image:  s.uploadSeatArt(ctx, target.Seat, target.Name, sub, badge, true),
			Buttons: []ui.Button{
				ui.QuickReplyButton(fmt.Sprintf("👉 Nominate %s", shortButtonName(target.Name)), fmt.Sprintf("%s %d", formatCommand(p, "nominate"), target.Seat)),
			},
		})
	}
	return fmt.Sprintf("Day %d · Nominate a Suspect", state.CurrentRound()), "Swipe through alive players and tap who you want on trial.", "Or type !nominate <seat>", cards
}

func (s *Service) buildTrialCard(ctx context.Context, target *models.Player, round int, forDM bool) ui.Card {
	p := s.cfg.Prefix
	body := fmt.Sprintf("⚖️ *#%d %s* is on trial!\nYou have *%s* to hear their defense. %s (or the Host) can tap *Done Defending* early to jump straight to voting.",
		target.Seat, target.Name, formatShortDuration(s.cfg.TrialDuration), target.Name)
	if forDM {
		body = fmt.Sprintf("⚖️ You are on trial in the group!\nMake your case in the group chat (%s). Tap below when you're ready for the vote.", formatShortDuration(s.cfg.TrialDuration))
	}

	return ui.Card{
		Title:  fmt.Sprintf("Trial · %s", target.Name),
		Body:   body,
		Footer: fmt.Sprintf("Day %d Trial · %s sits out the verdict vote", round, target.Name),
		Image:  s.uploadBanner(ctx, ui.BannerTrial, "ON TRIAL", fmt.Sprintf("#%d %s — %s to defend", target.Seat, target.Name, formatShortDuration(s.cfg.TrialDuration)), fmt.Sprintf("DAY %d TRIAL", round)),
		Buttons: []ui.Button{
			ui.QuickReplyButton("✅ Done Defending", formatCommand(p, "done")),
		},
	}
}

func (s *Service) buildVotingCard(ctx context.Context, state *game.GameState, target *models.Player) ui.Card {
	p := s.cfg.Prefix
	eligible := len(state.EligibleVoters())
	body := strings.Join([]string{
		fmt.Sprintf("🗳️ Decide *#%d %s*'s fate.", target.Seat, target.Name),
		fmt.Sprintf("Eligible voters: *%d* (%s sits out).", eligible, target.Name),
		"Strict majority of Guilty over Not Guilty eliminates them; ties acquit.",
	}, "\n\n")

	return ui.Card{
		Title:  fmt.Sprintf("Verdict · %s", target.Name),
		Body:   body,
		Footer: fmt.Sprintf("Timer: %s · Auto-resolves when all %d vote", formatShortDuration(s.cfg.VotingDuration), eligible),
		Image:  s.uploadBanner(ctx, ui.BannerVoting, "VERDICT VOTE", fmt.Sprintf("Guilty or Not Guilty for %s?", target.Name), "VOTING PHASE"),
		Buttons: []ui.Button{
			ui.QuickReplyButton("🔴 Guilty", formatCommand(p, "guilty")),
			ui.QuickReplyButton("🟢 Not Guilty", formatCommand(p, "notguilty")),
		},
	}
}

func (s *Service) buildGameOverCards(ctx context.Context, state *game.GameState, winner, outcomeText string) (ui.Card, []ui.Card) {
	p := s.cfg.Prefix
	bannerKind := ui.BannerVillageWin
	bannerTitle := "VILLAGE WINS"
	badge := "VICTORY"
	if winner == game.WinnerMafia {
		bannerKind = ui.BannerMafiaWin
		bannerTitle = "MAFIA WINS"
		badge = "SYNDICATE VICTORY"
	} else if winner == game.WinnerNone {
		bannerKind = ui.BannerHelp
		bannerTitle = "GAME ENDED"
		badge = "ENDED"
	}

	players := state.JoinedPlayers()
	lines := make([]string, 0, len(players)+2)
	lines = append(lines, fmt.Sprintf("🏆 *%s*", strings.TrimSpace(outcomeText)), "")

	revealCards := make([]ui.Card, 0, len(players))
	for _, pl := range players {
		status := "Alive"
		statusBadge := "ALIVE"
		if !pl.Alive {
			status = "Eliminated"
			statusBadge = "ELIMINATED"
		}
		botTag := ""
		if pl.IsBot {
			botTag = " 🤖"
		}
		lines = append(lines, fmt.Sprintf("#%d %s%s — %s *%s* (%s)", pl.Seat, pl.Name, botTag, game.RoleEmoji(pl.Role), pl.Role, status))

		revealCards = append(revealCards, ui.Card{
			Title:  fmt.Sprintf("#%d %s", pl.Seat, pl.Name),
			Body:   fmt.Sprintf("%s *%s*\nStatus: %s", game.RoleEmoji(pl.Role), pl.Role, status),
			Footer: "Final Role Reveal",
			Image:  s.uploadSeatArt(ctx, pl.Seat, pl.Name, fmt.Sprintf("%s · %s", pl.Role, status), fmt.Sprintf("SEAT #%d · %s", pl.Seat, statusBadge), pl.Alive),
			Buttons: []ui.Button{
				ui.QuickReplyButton("🔄 Play Again", formatCommand(p, "startgame")),
			},
		})
	}

	summaryCard := ui.Card{
		Title:  "Game Over",
		Body:   strings.Join(lines, "\n"),
		Footer: "Tap Play Again to open a fresh lobby",
		Image:  s.uploadBanner(ctx, bannerKind, bannerTitle, outcomeText, badge),
		Buttons: []ui.Button{
			ui.QuickReplyButton("🔄 Play Again", formatCommand(p, "startgame")),
			ui.QuickReplyButton("📖 Role Guide", formatCommand(p, "roles")),
		},
	}

	return summaryCard, revealCards
}

func (s *Service) buildStatusCard(ctx context.Context, state *game.GameState) ui.Card {
	p := s.cfg.Prefix
	phase := state.Phase()
	round := state.CurrentRound()
	rem := game.Remaining(state)

	players := state.JoinedPlayers()
	roster := make([]string, 0, len(players))
	for _, pl := range players {
		icon := "🟢"
		if !pl.Alive {
			icon = "💀"
		}
		botTag := ""
		if pl.IsBot {
			botTag = " 🤖"
		}
		roster = append(roster, fmt.Sprintf("%s #%d %s%s", icon, pl.Seat, pl.Name, botTag))
	}

	header := fmt.Sprintf("Phase: *%s*", phase)
	if round > 0 {
		header = fmt.Sprintf("Round %d · Phase: *%s*", round, phase)
	}
	if rem > 0 {
		header += fmt.Sprintf(" · ⏳ %s left", formatShortDuration(rem))
	}

	parts := []string{header, strings.Join(roster, "\n")}

	switch phase {
	case models.PhaseDay:
		if tallies := state.NominationTallyList(); len(tallies) > 0 {
			nomLines := make([]string, 0, len(tallies))
			for _, t := range tallies {
				nomLines = append(nomLines, fmt.Sprintf("• #%d %s: %d", t.Target.Seat, t.Target.Name, t.Count))
			}
			parts = append(parts, "*Nominations:*\n"+strings.Join(nomLines, "\n"))
		}
		skips, needed := state.SkipVoteStatus()
		if skips > 0 {
			parts = append(parts, fmt.Sprintf("Skip votes: *%d/%d*", skips, needed))
		}
	case models.PhaseTrial:
		if accused := state.GetPlayerByKey(state.GetTrialTarget()); accused != nil {
			parts = append(parts, fmt.Sprintf("On trial: *#%d %s*", accused.Seat, accused.Name))
		}
	case models.PhaseVoting:
		guilty, notGuilty, eligible, voted := state.TrialTally()
		if accused := state.GetPlayerByKey(state.GetTrialTarget()); accused != nil {
			parts = append(parts, fmt.Sprintf("On trial: *#%d %s*\n🔴 Guilty: *%d* · 🟢 Not Guilty: *%d* (%d/%d voted)", accused.Seat, accused.Name, guilty, notGuilty, voted, eligible))
		}
	}

	var buttons []ui.Button
	switch phase {
	case models.PhaseLobby:
		buttons = []ui.Button{
			ui.QuickReplyButton("✅ Join", formatCommand(p, "join")),
			ui.QuickReplyButton("🚀 Begin", formatCommand(p, "begin")),
		}
	case models.PhaseDay:
		buttons = []ui.Button{
			ui.QuickReplyButton("🎯 Nominate", formatCommand(p, "nominate")),
			ui.QuickReplyButton("⏭️ Skip Day", formatCommand(p, "skip")),
		}
	case models.PhaseTrial:
		buttons = []ui.Button{
			ui.QuickReplyButton("✅ Done Defending", formatCommand(p, "done")),
		}
	case models.PhaseVoting:
		buttons = []ui.Button{
			ui.QuickReplyButton("🔴 Guilty", formatCommand(p, "guilty")),
			ui.QuickReplyButton("🟢 Not Guilty", formatCommand(p, "notguilty")),
		}
	}

	return ui.Card{
		Title:   "Game Status",
		Body:    strings.Join(parts, "\n\n"),
		Footer:  fmt.Sprintf("Alive: %d/%d", state.AliveCount(), len(players)),
		Buttons: buttons,
	}
}

func shortButtonName(name string) string {
	name = strings.TrimSpace(name)
	runes := []rune(name)
	if len(runes) <= 12 {
		return name
	}
	return string(runes[:11]) + "…"
}

func formatShortDuration(d time.Duration) string {
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	mins := int(d / time.Minute)
	secs := int((d % time.Minute) / time.Second)
	if secs == 0 {
		return fmt.Sprintf("%dm", mins)
	}
	return fmt.Sprintf("%dm%02ds", mins, secs)
}
