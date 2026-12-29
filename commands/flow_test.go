package commands

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"mafia-bot/config"
	"mafia-bot/game"
	"mafia-bot/models"
	"mafia-bot/ui"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

type recordedSend struct {
	kind     string // "group_text", "dm_text", "group_card", "dm_card", "group_carousel", "dm_carousel"
	to       types.JID
	text     string
	card     ui.Card
	title    string
	cards    []ui.Card
}

type fakeMessenger struct {
	mu      sync.Mutex
	sends   []recordedSend
	uploads int
}

func (f *fakeMessenger) record(s recordedSend) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sends = append(f.sends, s)
}

func (f *fakeMessenger) snapshot() []recordedSend {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]recordedSend, len(f.sends))
	copy(out, f.sends)
	return out
}

func (f *fakeMessenger) SendGroup(_ context.Context, groupJID types.JID, text string) error {
	f.record(recordedSend{kind: "group_text", to: groupJID, text: text})
	return nil
}

func (f *fakeMessenger) SendDM(_ context.Context, userJID types.JID, text string) error {
	f.record(recordedSend{kind: "dm_text", to: userJID, text: text})
	return nil
}

func (f *fakeMessenger) SendGroupCard(_ context.Context, groupJID types.JID, card ui.Card) error {
	f.record(recordedSend{kind: "group_card", to: groupJID, card: card})
	return nil
}

func (f *fakeMessenger) SendDMCard(_ context.Context, userJID types.JID, card ui.Card) error {
	f.record(recordedSend{kind: "dm_card", to: userJID, card: card})
	return nil
}

func (f *fakeMessenger) SendGroupCarousel(_ context.Context, groupJID types.JID, title, body, _ string, cards []ui.Card) error {
	f.record(recordedSend{kind: "group_carousel", to: groupJID, title: title, text: body, cards: cards})
	return nil
}

func (f *fakeMessenger) SendDMCarousel(_ context.Context, userJID types.JID, title, body, _ string, cards []ui.Card) error {
	f.record(recordedSend{kind: "dm_carousel", to: userJID, title: title, text: body, cards: cards})
	return nil
}

func (f *fakeMessenger) UploadPNG(_ context.Context, cacheKey string, data []byte) (*waE2E.ImageMessage, error) {
	f.mu.Lock()
	f.uploads++
	f.mu.Unlock()
	return &waE2E.ImageMessage{
		Mimetype:   proto.String("image/png"),
		URL:        proto.String("https://mmg.whatsapp.net/" + cacheKey),
		FileLength: proto.Uint64(uint64(len(data))),
	}, nil
}

func (f *fakeMessenger) DeleteMsg(_ context.Context, _, _ types.JID, _ types.MessageID) error {
	return nil
}

func testConfig() config.AppConfig {
	return config.AppConfig{
		Prefix:             "!",
		MinPlayers:         5,
		InteractiveUI:      true,
		NightDuration:      2 * time.Minute,
		DayDuration:        5 * time.Minute,
		NominationDuration: 1 * time.Minute,
		TrialDuration:      1 * time.Minute,
		VotingDuration:     1 * time.Minute,
	}
}

func TestFullFivePlayerInteractiveGameFlow(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig()
	games := game.NewRegistry()
	msg := &fakeMessenger{}
	router := NewRouter(cfg, types.EmptyJID, games, msg)

	group := types.NewJID("120363999", types.GroupServer)
	names := []string{"Aarav", "Priya", "Rohan", "Maya", "Kabir"}
	jids := make([]types.JID, 5)
	for i := range names {
		jids[i] = types.NewJID(fmt.Sprintf("91990000000%d", i+1), types.DefaultUserServer)
	}

	// 1. Host opens lobby -> auto-joins as Seat #1
	router.HandleMessage(ctx, InboundMessage{
		ChatJID: group, SenderJID: jids[0], PushName: names[0], Text: "!startgame", IsGroup: true,
	})
	state := games.Get(group)
	if state == nil || state.PlayerCount() != 1 {
		t.Fatalf("expected lobby with auto-joined host, got state=%v count=%d", state, state.PlayerCount())
	}

	// 2. Remaining 4 players join
	for i := 1; i < 5; i++ {
		router.HandleMessage(ctx, InboundMessage{
			ChatJID: group, SenderJID: jids[i], PushName: names[i], Text: "!join", IsGroup: true,
		})
	}
	if state.PlayerCount() != 5 {
		t.Fatalf("player count = %d, want 5", state.PlayerCount())
	}

	// 3. Host begins game
	router.HandleMessage(ctx, InboundMessage{
		ChatJID: group, SenderJID: jids[0], PushName: names[0], Text: "!begin", IsGroup: true,
	})
	if state.Phase() != models.PhaseNight {
		t.Fatalf("phase after begin = %s, want NIGHT", state.Phase())
	}

	// Verify 5 role reveal DM cards + 3 night action DM carousels (Mafia, Doctor, Police) + 2 Villager sleep cards
	var roleRevealCards, nightCarousels, sleepCards int
	for _, s := range msg.snapshot() {
		if s.kind == "dm_card" && strings.HasPrefix(s.card.Title, "Your Role:") {
			roleRevealCards++
		}
		if s.kind == "dm_carousel" && strings.HasPrefix(s.title, "Night 1") {
			nightCarousels++
		}
		if s.kind == "dm_card" && s.card.Title == "Night 1" {
			sleepCards++
		}
	}
	if roleRevealCards != 5 || nightCarousels != 3 || sleepCards != 2 {
		t.Fatalf("night DMs = (reveals=%d, carousels=%d, sleep=%d), want (5, 3, 2)", roleRevealCards, nightCarousels, sleepCards)
	}

	// Locate roles
	var mafia, doctor, police *models.Player
	var villagers []*models.Player
	for _, p := range state.JoinedPlayers() {
		switch p.Role {
		case models.RoleMafia:
			mafia = p
		case models.RoleDoctor:
			doctor = p
		case models.RolePolice:
			police = p
		case models.RoleVillager:
			villagers = append(villagers, p)
		}
	}

	// 4. Night 1 actions: Mafia targets villager[0], Doctor saves villager[1], Police checks Mafia
	router.HandleMessage(ctx, InboundMessage{
		ChatJID: mafia.JID, SenderJID: mafia.JID, PushName: mafia.Name,
		Text: fmt.Sprintf("!kill %d", villagers[0].Seat), IsGroup: false,
	})
	router.HandleMessage(ctx, InboundMessage{
		ChatJID: doctor.JID, SenderJID: doctor.JID, PushName: doctor.Name,
		Text: fmt.Sprintf("!save %d", villagers[1].Seat), IsGroup: false,
	})
	router.HandleMessage(ctx, InboundMessage{
		ChatJID: police.JID, SenderJID: police.JID, PushName: police.Name,
		Text: fmt.Sprintf("!investigate %d", mafia.Seat), IsGroup: false,
	})

	// Night should auto-resolve into Day 1 with villager[0] eliminated
	if state.Phase() != models.PhaseDay {
		t.Fatalf("phase after all night actions = %s, want DAY", state.Phase())
	}
	if villagers[0].Alive {
		t.Fatal("expected Mafia's Night 1 target to be eliminated")
	}

	// 5. Player taps Nominate button ("!nominate" with no args) -> sends Suspect Carousel
	router.HandleMessage(ctx, InboundMessage{
		ChatJID: group, SenderJID: police.JID, PushName: police.Name, Text: "!nominate", IsGroup: true,
	})
	foundSuspectCarousel := false
	for _, s := range msg.snapshot() {
		if s.kind == "group_carousel" && strings.Contains(s.title, "Nominate a Suspect") && len(s.cards) == 4 {
			foundSuspectCarousel = true
		}
	}
	if !foundSuspectCarousel {
		t.Fatal("expected 4-card Suspect Carousel in group chat")
	}

	// 6. All 4 alive players nominate -> advances immediately to Trial on Mafia
	for _, p := range state.AlivePlayers() {
		targetSeat := mafia.Seat
		if p == mafia {
			targetSeat = police.Seat
		}
		router.HandleMessage(ctx, InboundMessage{
			ChatJID: group, SenderJID: p.JID, PushName: p.Name,
			Text: fmt.Sprintf("!nominate %d", targetSeat), IsGroup: true,
		})
	}
	if state.Phase() != models.PhaseTrial {
		t.Fatalf("phase after all alive nominated = %s, want TRIAL", state.Phase())
	}
	if state.GetTrialTarget() != game.NormalizeJID(mafia.JID) {
		t.Fatalf("trial target = %s, want Mafia", state.GetTrialTarget())
	}

	// 7. Accused taps "Done Defending" (!done) -> immediately enters Voting
	router.HandleMessage(ctx, InboundMessage{
		ChatJID: group, SenderJID: mafia.JID, PushName: mafia.Name, Text: "!done", IsGroup: true,
	})
	if state.Phase() != models.PhaseVoting {
		t.Fatalf("phase after !done = %s, want VOTING", state.Phase())
	}

	// 8. Accused tries voting -> rejected; remaining 3 alive players vote Guilty -> Village wins!
	router.HandleMessage(ctx, InboundMessage{
		ChatJID: group, SenderJID: mafia.JID, PushName: mafia.Name, Text: "!notguilty", IsGroup: true,
	})
	for _, p := range state.EligibleVoters() {
		router.HandleMessage(ctx, InboundMessage{
			ChatJID: group, SenderJID: p.JID, PushName: p.Name, Text: "!guilty", IsGroup: true,
		})
	}

	// Game should be over and cleaned up from registry
	if games.Get(group) != nil {
		t.Fatal("expected completed game to be deleted from registry")
	}

	foundGameOverCard := false
	foundRevealCarousel := false
	for _, s := range msg.snapshot() {
		if s.kind == "group_card" && s.card.Title == "Game Over" && strings.Contains(s.card.Body, "Village win") {
			foundGameOverCard = true
		}
		if s.kind == "group_carousel" && s.title == "Final Role Reveal" && len(s.cards) == 5 {
			foundRevealCarousel = true
		}
	}
	if !foundGameOverCard || !foundRevealCarousel {
		t.Fatalf("game over outputs = (card=%v, revealCarousel=%v), want (true, true)", foundGameOverCard, foundRevealCarousel)
	}
}

func TestBotModeDoesNotLeakSecretsToHostDM(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig()
	games := game.NewRegistry()
	msg := &fakeMessenger{}
	router := NewRouter(cfg, types.EmptyJID, games, msg)

	group := types.NewJID("120363888", types.GroupServer)
	host := types.NewJID("919900000099", types.DefaultUserServer)

	router.HandleMessage(ctx, InboundMessage{
		ChatJID: group, SenderJID: host, PushName: "Aarav", Text: "!startgame", IsGroup: true,
	})
	router.HandleMessage(ctx, InboundMessage{
		ChatJID: group, SenderJID: host, PushName: "Aarav", Text: "!bots enable", IsGroup: true,
	})
	router.HandleMessage(ctx, InboundMessage{
		ChatJID: group, SenderJID: host, PushName: "Aarav", Text: "!begin", IsGroup: true,
	})

	state := games.Get(group)
	if state == nil || state.BotPlayerCount() != 4 {
		t.Fatalf("expected 4 bots filled, got %v", state)
	}

	// Trigger bot night actions synchronously via service
	router.service.runBotNight(ctx, state.GroupKey())

	for _, s := range msg.snapshot() {
		if (s.kind == "dm_text" || s.kind == "dm_card") && strings.Contains(strings.ToLower(s.text+s.card.Body), "[bot action]") {
			t.Fatalf("bot secret leaked to host DM: %+v", s)
		}
	}

	// Clean up timer
	game.CancelTimer(state)
}
