package commands

import (
	"context"
	"fmt"
	"log"
	"strings"

	"mafia-bot/game"
	"mafia-bot/models"
)

func (r *Router) routeHelp(ctx context.Context, msg InboundMessage) {
	card := r.service.buildHelpCard(ctx)
	if msg.IsGroup {
		_ = r.service.messenger.SendGroupCard(ctx, msg.ChatJID, card)
		return
	}
	_ = r.service.messenger.SendDMCard(ctx, msg.SenderJID, card)
}

func (r *Router) routeRoles(ctx context.Context, msg InboundMessage) {
	title, body, footer, cards := r.service.buildRoleGuideCarousel(ctx)
	if msg.IsGroup {
		_ = r.service.messenger.SendGroupCarousel(ctx, msg.ChatJID, title, body, footer, cards)
		return
	}
	_ = r.service.messenger.SendDMCarousel(ctx, msg.SenderJID, title, body, footer, cards)
}

func (r *Router) routeStatus(ctx context.Context, msg InboundMessage) {
	var state *game.GameState
	if msg.IsGroup {
		state = r.games.Get(msg.ChatJID)
	} else {
		state, _ = r.lookupPlayerGame(msg)
	}
	if state == nil {
		r.replyError(ctx, msg, fmt.Sprintf("No active game right now. Run %s in a group to open a lobby.", formatCommand(r.cfg.Prefix, "startgame")))
		return
	}

	card := r.service.buildStatusCard(ctx, state)
	if msg.IsGroup {
		_ = r.service.messenger.SendGroupCard(ctx, msg.ChatJID, card)
		return
	}
	_ = r.service.messenger.SendDMCard(ctx, msg.SenderJID, card)
}

func (r *Router) routeStartGame(ctx context.Context, msg InboundMessage) {
	if !msg.IsGroup {
		r.replyError(ctx, msg, "Start a Mafia lobby inside a WhatsApp group chat.")
		return
	}
	if state := r.games.Get(msg.ChatJID); state != nil {
		r.replyError(ctx, msg, "A game is already running in this group.")
		return
	}
	if err := r.service.StartLobby(ctx, msg); err != nil {
		r.replyError(ctx, msg, err.Error())
	}
}

func (r *Router) routeJoin(ctx context.Context, msg InboundMessage) {
	if !msg.IsGroup {
		return
	}

	state := r.games.Get(msg.ChatJID)
	if state == nil {
		r.replyError(ctx, msg, fmt.Sprintf("No lobby is open. Use %s first.", formatCommand(r.cfg.Prefix, "startgame")))
		return
	}
	if state.Phase() != models.PhaseLobby {
		r.replyError(ctx, msg, "You can't join once the game has already started.")
		return
	}

	if err := r.service.JoinLobby(ctx, state, msg); err != nil {
		r.replyError(ctx, msg, err.Error())
	}
}

func (r *Router) routeLeave(ctx context.Context, msg InboundMessage) {
	if !msg.IsGroup {
		return
	}

	state := r.games.Get(msg.ChatJID)
	if state == nil {
		r.replyError(ctx, msg, "There's no open lobby to leave.")
		return
	}
	if state.Phase() != models.PhaseLobby {
		r.replyError(ctx, msg, "You can't leave once the game has started.")
		return
	}

	if err := r.service.LeaveLobby(ctx, state, msg); err != nil {
		r.replyError(ctx, msg, err.Error())
	}
}

func (r *Router) routeBegin(ctx context.Context, msg InboundMessage) {
	if !msg.IsGroup {
		return
	}

	state := r.games.Get(msg.ChatJID)
	if state == nil {
		r.replyError(ctx, msg, "No lobby is open right now.")
		return
	}
	if state.Phase() != models.PhaseLobby {
		r.replyError(ctx, msg, "This game has already begun.")
		return
	}
	if !r.isHost(state, msg) {
		r.replyError(ctx, msg, fmt.Sprintf("Only the host can use %s.", formatCommand(r.cfg.Prefix, "begin")))
		return
	}
	if state.HumanPlayerCount() == 0 {
		r.replyError(ctx, msg, "At least one real player needs to join the lobby first.")
		return
	}
	if state.BotsEnabled() && state.PlayerCount() < r.cfg.MinPlayers {
		added := game.FillBotSeats(state, r.cfg.MinPlayers)
		if len(added) > 0 {
			names := make([]string, 0, len(added))
			for _, player := range added {
				names = append(names, fmt.Sprintf("#%d %s", player.Seat, player.Name))
			}
			log.Printf("filled bot seats group=%s added=%v", state.Game.GroupJID, names)
			_ = r.service.messenger.SendGroup(ctx, state.Game.GroupJID, fmt.Sprintf("🤖 Filled %d empty seats with bots: %s", len(added), strings.Join(names, ", ")))
		}
	}
	if state.PlayerCount() < r.cfg.MinPlayers {
		r.replyError(ctx, msg, fmt.Sprintf("Need at least %d players to begin (currently %d). Tap Join or run %s.", r.cfg.MinPlayers, state.PlayerCount(), formatCommand(r.cfg.Prefix, "bots enable")))
		return
	}

	if err := r.service.BeginGame(ctx, state); err != nil {
		r.replyError(ctx, msg, err.Error())
	}
}

func (r *Router) routeEndGame(ctx context.Context, msg InboundMessage) {
	if !msg.IsGroup {
		return
	}

	state := r.games.Get(msg.ChatJID)
	if state == nil {
		r.replyError(ctx, msg, "There's no active game to end.")
		return
	}
	if !r.isHost(state, msg) {
		r.replyError(ctx, msg, fmt.Sprintf("Only the host can use %s.", formatCommand(r.cfg.Prefix, "endgame")))
		return
	}

	if err := r.service.ForceEndGame(ctx, state, "Host ended the game."); err != nil {
		r.replyError(ctx, msg, err.Error())
	}
}

func (s *Service) StartLobby(ctx context.Context, msg InboundMessage) error {
	state, err := s.games.Create(msg.ChatJID, msg.SenderJID)
	if err != nil {
		return err
	}
	host, _ := state.AddPlayer(msg.SenderJID, msg.PushName)
	log.Printf("lobby opened group=%s host=%s(%s)", state.Game.GroupJID, host.Name, msg.SenderJID)

	card := s.buildLobbyCard(ctx, state, fmt.Sprintf("🎭 *%s* opened a Mafia lobby and took Seat #1.", host.Name))
	return s.messenger.SendGroupCard(ctx, state.Game.GroupJID, card)
}

func (s *Service) JoinLobby(ctx context.Context, state *game.GameState, msg InboundMessage) error {
	player, newlyJoined := state.AddPlayer(msg.SenderJID, msg.PushName)
	if !newlyJoined {
		return s.messenger.SendGroup(ctx, state.Game.GroupJID, fmt.Sprintf("You're already seated at #%d (%s).", player.Seat, player.Name))
	}
	log.Printf("player joined group=%s player=%s seat=%d total=%d", state.Game.GroupJID, player.Name, player.Seat, state.PlayerCount())

	headline := fmt.Sprintf("✅ *%s* joined Seat #%d.", player.Name, player.Seat)
	if state.PlayerCount() >= s.cfg.MinPlayers {
		headline += " Ready to begin!"
	}
	return s.messenger.SendGroupCard(ctx, state.Game.GroupJID, s.buildLobbyCard(ctx, state, headline))
}

func (s *Service) LeaveLobby(ctx context.Context, state *game.GameState, msg InboundMessage) error {
	removed, newHost, empty, err := state.RemovePlayer(msg.SenderJID)
	if err != nil {
		return err
	}
	log.Printf("player left group=%s player=%s empty=%t", state.Game.GroupJID, removed.Name, empty)

	if empty {
		game.CancelTimer(state)
		s.games.Delete(state.Game.GroupJID)
		return s.messenger.SendGroup(ctx, state.Game.GroupJID, fmt.Sprintf("🚪 %s left. Lobby closed since no human players remain.", removed.Name))
	}

	headline := fmt.Sprintf("🚪 *%s* left the lobby.", removed.Name)
	if newHost != nil {
		headline += fmt.Sprintf(" 👑 *%s* is now the Host.", newHost.Name)
	}
	return s.messenger.SendGroupCard(ctx, state.Game.GroupJID, s.buildLobbyCard(ctx, state, headline))
}

func (s *Service) BeginGame(ctx context.Context, state *game.GameState) error {
	state.LockTransition()
	defer state.UnlockTransition()

	if state.Phase() != models.PhaseLobby {
		return nil
	}
	if err := game.AssignRoles(state); err != nil {
		return err
	}
	log.Printf("game beginning group=%s players=%d", state.Game.GroupJID, state.PlayerCount())
	for _, player := range state.JoinedPlayers() {
		log.Printf("role assigned group=%s seat=%d player=%s role=%s", state.Game.GroupJID, player.Seat, player.Name, player.Role)
	}

	for _, player := range state.JoinedPlayers() {
		if player.IsBot {
			continue
		}
		card := s.buildRoleRevealCard(ctx, state, player)
		if err := s.messenger.SendDMCard(ctx, player.JID, card); err != nil {
			log.Printf("role reveal dm failed player=%s err=%v", player.Name, err)
		}
	}

	return s.startNightLocked(ctx, state)
}

func (s *Service) ForceEndGame(ctx context.Context, state *game.GameState, reason string) error {
	state.LockTransition()
	defer state.UnlockTransition()

	game.CancelTimer(state)
	wasLobby := state.Phase() == models.PhaseLobby
	game.EnterEnded(state)
	log.Printf("game force ended group=%s reason=%q", state.Game.GroupJID, reason)

	if wasLobby {
		s.games.Delete(state.Game.GroupJID)
		return s.messenger.SendGroup(ctx, state.Game.GroupJID, "🛑 "+reason)
	}

	summaryCard, revealCards := s.buildGameOverCards(ctx, state, game.WinnerNone, reason)
	_ = s.messenger.SendGroupCard(ctx, state.Game.GroupJID, summaryCard)
	if len(revealCards) >= 2 {
		_ = s.messenger.SendGroupCarousel(ctx, state.Game.GroupJID, "Final Role Reveal", "Swipe to see everyone's role.", "Mafia for WhatsApp", revealCards)
	}
	s.games.Delete(state.Game.GroupJID)
	return nil
}
