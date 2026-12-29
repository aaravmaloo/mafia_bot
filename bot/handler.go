package bot

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"time"

	"mafia-bot/commands"
	"mafia-bot/game"
	"mafia-bot/models"
	"mafia-bot/ui"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

const commandTimeout = 25 * time.Second

type Handler struct {
	client          *Client
	sender          *Sender
	router          *commands.Router
	games           *game.Registry
	allowedGroupKey string
	commandPrefix   string
}

func NewHandler(client *Client, sender *Sender, router *commands.Router, games *game.Registry, allowedGroup types.JID, commandPrefix string) *Handler {
	allowedKey := ""
	if !allowedGroup.IsEmpty() {
		allowedKey = game.NormalizeJID(allowedGroup)
	}

	return &Handler{
		client:          client,
		sender:          sender,
		router:          router,
		games:           games,
		allowedGroupKey: allowedKey,
		commandPrefix:   commandPrefix,
	}
}

func (h *Handler) HandleEvent(evt any) {
	switch event := evt.(type) {
	case *events.Message:
		h.handleMessage(event)
	case *events.Connected:
		log.Printf("whatsapp connected")
	case *events.Disconnected:
		log.Printf("whatsapp disconnected")
		h.client.ScheduleReconnect()
	case *events.LoggedOut:
		log.Printf("whatsapp logged out: %s", event.PermanentDisconnectDescription())
	}
}

func (h *Handler) handleMessage(evt *events.Message) {
	if evt.Message == nil && evt.RawMessage != nil {
		evt = evt.UnwrapRaw()
	}
	if evt.Message == nil || evt.IsEdit {
		return
	}
	if evt.Info.IsIncomingBroadcast() || evt.Info.Chat.Server == types.BroadcastServer || evt.Info.Chat.Server == types.NewsletterServer {
		return
	}
	if h.sender != nil && h.sender.WasSentByBot(evt.Info.ID) {
		return
	}
	if evt.Info.IsGroup && h.allowedGroupKey != "" && game.NormalizeJID(evt.Info.Chat) != h.allowedGroupKey {
		return
	}

	rawInput := extractInput(evt.Message)
	trimmed := strings.TrimSpace(rawInput)

	// Guard against self-echoed bot plain text if echo arrived before sentID was recorded.
	if evt.Info.IsFromMe && (strings.HasPrefix(trimmed, ui.BrandPrefix) || strings.HasPrefix(trimmed, "*"+ui.BrandPrefix)) {
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
		defer cancel()

		canonicalSender := h.resolveCanonicalUserJID(ctx, evt.Info)
		alternates := h.collectSenderAlternates(evt, canonicalSender)

		if h.shouldBlockDeadPlayer(ctx, evt, canonicalSender, alternates, trimmed) {
			return
		}

		if trimmed == "" {
			return
		}
		if h.commandPrefix != "" && !strings.HasPrefix(trimmed, h.commandPrefix) {
			return
		}

		log.Printf("incoming command chat=%s sender=%s group=%t text=%q", evt.Info.Chat, canonicalSender, evt.Info.IsGroup, trimmed)

		inbound := commands.InboundMessage{
			ChatJID:          evt.Info.Chat,
			SenderJID:        canonicalSender,
			SenderAlternates: alternates,
			MessageID:        evt.Info.ID,
			PushName:         evt.Info.PushName,
			Text:             trimmed,
			IsGroup:          evt.Info.IsGroup,
			Mentions:         h.extractResolvedMentions(ctx, evt.Message),
		}
		h.router.HandleMessage(ctx, inbound)
	}()
}

func (h *Handler) shouldBlockDeadPlayer(ctx context.Context, evt *events.Message, canonicalSender types.JID, alternates []types.JID, trimmed string) bool {
	if !evt.Info.IsGroup {
		return false
	}

	state := h.games.Get(evt.Info.Chat)
	if state == nil {
		return false
	}
	phase := state.Phase()
	if phase == models.PhaseLobby || phase == models.PhaseEnded {
		return false
	}

	aliases := append([]types.JID{canonicalSender}, alternates...)
	player := state.GetPlayerAny(aliases...)
	if player == nil || player.Alive {
		return false
	}

	// Allow spectators/dead players to check read-only info, and allow host to end game.
	if h.commandPrefix != "" && strings.HasPrefix(trimmed, h.commandPrefix) {
		fields := strings.Fields(strings.TrimPrefix(trimmed, h.commandPrefix))
		if len(fields) > 0 {
			switch strings.ToLower(fields[0]) {
			case "status", "players", "help", "rules", "roles":
				return false
			case "endgame":
				if state.HostKey() == game.NormalizeJID(canonicalSender) {
					return false
				}
			}
		}
	}

	log.Printf("dead player message blocked sender=%s chat=%s", canonicalSender, evt.Info.Chat)
	if h.sender != nil {
		_ = h.sender.DeleteMsg(ctx, evt.Info.Chat, evt.Info.Sender, evt.Info.ID)
	}
	return true
}

// resolveCanonicalUserJID normalizes LID and multi-device JIDs to a bare PN JID when available,
// so players stay matched consistently across DMs and group chats.
func (h *Handler) resolveCanonicalUserJID(ctx context.Context, info types.MessageInfo) types.JID {
	if info.IsFromMe && h.client != nil && h.client.WA != nil && h.client.WA.Store != nil && h.client.WA.Store.ID != nil {
		return h.client.WA.Store.ID.ToNonAD()
	}
	if info.Sender.Server == types.DefaultUserServer {
		return info.Sender.ToNonAD()
	}
	if info.SenderAlt.Server == types.DefaultUserServer {
		return info.SenderAlt.ToNonAD()
	}
	if info.Sender.Server == types.HiddenUserServer && h.client != nil && h.client.WA != nil && h.client.WA.Store != nil && h.client.WA.Store.LIDs != nil {
		pn, err := h.client.WA.Store.LIDs.GetPNForLID(ctx, info.Sender.ToNonAD())
		if err != nil {
			log.Printf("LID lookup failed for %s: %v", info.Sender, err)
		} else if !pn.IsEmpty() {
			return pn.ToNonAD()
		}
	}
	return info.Sender.ToNonAD()
}

func (h *Handler) collectSenderAlternates(evt *events.Message, canonical types.JID) []types.JID {
	alts := make([]types.JID, 0, 3)
	for _, candidate := range []types.JID{evt.Info.Sender, evt.Info.SenderAlt, evt.Info.RecipientAlt} {
		if candidate.IsEmpty() {
			continue
		}
		bare := candidate.ToNonAD()
		if bare != canonical {
			alts = append(alts, bare)
		}
	}
	return alts
}

// extractInput returns text from plain/extended messages or the selected ID from interactive button/list/carousel taps.
func extractInput(msg *waProto.Message) string {
	unwrapped := events.UnwrapMessage(msg)
	if unwrapped == nil {
		return ""
	}
	if s := unwrapped.GetConversation(); s != "" {
		return s
	}
	if s := unwrapped.GetExtendedTextMessage().GetText(); s != "" {
		return s
	}
	if s := unwrapped.GetTemplateButtonReplyMessage().GetSelectedID(); s != "" {
		return s
	}
	if s := unwrapped.GetButtonsResponseMessage().GetSelectedButtonID(); s != "" {
		return s
	}
	if s := unwrapped.GetListResponseMessage().GetSingleSelectReply().GetSelectedRowID(); s != "" {
		return s
	}
	if raw := unwrapped.GetInteractiveResponseMessage().GetNativeFlowResponseMessage().GetParamsJSON(); raw != "" {
		var parsed struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal([]byte(raw), &parsed); err == nil && parsed.ID != "" {
			return parsed.ID
		}
	}
	if s := unwrapped.GetImageMessage().GetCaption(); s != "" {
		return s
	}
	if s := unwrapped.GetVideoMessage().GetCaption(); s != "" {
		return s
	}
	if s := unwrapped.GetDocumentMessage().GetCaption(); s != "" {
		return s
	}
	return ""
}

func (h *Handler) extractResolvedMentions(ctx context.Context, message *waProto.Message) []types.JID {
	unwrapped := events.UnwrapMessage(message)
	if unwrapped == nil {
		return nil
	}

	var rawMentions []string
	switch {
	case unwrapped.GetExtendedTextMessage().GetContextInfo() != nil:
		rawMentions = unwrapped.GetExtendedTextMessage().GetContextInfo().GetMentionedJID()
	case unwrapped.GetImageMessage().GetContextInfo() != nil:
		rawMentions = unwrapped.GetImageMessage().GetContextInfo().GetMentionedJID()
	case unwrapped.GetVideoMessage().GetContextInfo() != nil:
		rawMentions = unwrapped.GetVideoMessage().GetContextInfo().GetMentionedJID()
	case unwrapped.GetDocumentMessage().GetContextInfo() != nil:
		rawMentions = unwrapped.GetDocumentMessage().GetContextInfo().GetMentionedJID()
	}

	mentions := make([]types.JID, 0, len(rawMentions))
	for _, raw := range rawMentions {
		jid, err := types.ParseJID(raw)
		if err != nil {
			continue
		}
		bare := jid.ToNonAD()
		if bare.Server == types.HiddenUserServer && h.client != nil && h.client.WA != nil && h.client.WA.Store != nil && h.client.WA.Store.LIDs != nil {
			if pn, err := h.client.WA.Store.LIDs.GetPNForLID(ctx, bare); err == nil && !pn.IsEmpty() {
				mentions = append(mentions, pn.ToNonAD())
				continue
			}
		}
		mentions = append(mentions, bare)
	}
	return mentions
}
