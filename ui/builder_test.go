package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"strings"
	"testing"

	"mafia-bot/models"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

type fakeWAClient struct {
	failInteractive bool
	sent            []*waE2E.Message
	nodes           [][]waBinary.Node
	uploads         int
}

func (f *fakeWAClient) SendMessage(_ context.Context, _ types.JID, message *waE2E.Message, extra ...whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error) {
	if f.failInteractive && message.GetInteractiveMessage() != nil {
		return whatsmeow.SendResponse{}, errors.New("client rejected interactive")
	}
	f.sent = append(f.sent, message)
	var captured []waBinary.Node
	for _, ex := range extra {
		if ex.AdditionalNodes != nil {
			captured = append(captured, (*ex.AdditionalNodes)...)
		}
	}
	f.nodes = append(f.nodes, captured)
	return whatsmeow.SendResponse{ID: types.MessageID("msg-" + string(rune('0'+len(f.sent))))}, nil
}

func (f *fakeWAClient) Upload(_ context.Context, plaintext []byte, _ whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
	f.uploads++
	return whatsmeow.UploadResponse{
		URL:        "https://mmg.whatsapp.net/test.png",
		DirectPath: "/v/t62/test.png",
		MediaKey:   []byte("key"),
		FileLength: uint64(len(plaintext)),
	}, nil
}

func TestBuildInteractiveCardAndButtons(t *testing.T) {
	img := &waE2E.ImageMessage{
		URL:      proto.String("https://mmg.whatsapp.net/banner.png"),
		Mimetype: proto.String("image/png"),
	}
	msg, err := BuildInteractiveCard(Card{
		Title:  "Lobby",
		Body:   "5 seats minimum",
		Footer: "Tap to join",
		Image:  img,
		Buttons: []Button{
			QuickReplyButton("Join", "!join"),
			SingleSelectButton("Pick Target", []SelectSection{
				{
					Title: "Alive Players",
					Rows: []SelectRow{
						{Title: "Aarav", Description: "Seat #1", ID: "!nominate 1"},
					},
				},
			}),
		},
	})
	if err != nil {
		t.Fatalf("BuildInteractiveCard: %v", err)
	}

	im := msg.GetInteractiveMessage()
	if im == nil {
		t.Fatal("expected direct InteractiveMessage")
	}
	if !strings.HasPrefix(im.GetHeader().GetTitle(), BrandPrefix) {
		t.Fatalf("title = %q, want %q prefix", im.GetHeader().GetTitle(), BrandPrefix)
	}
	if !im.GetHeader().GetHasMediaAttachment() || im.GetHeader().GetImageMessage() == nil {
		t.Fatal("expected image attachment")
	}

	btns := im.GetNativeFlowMessage().GetButtons()
	if len(btns) != 2 {
		t.Fatalf("len(buttons) = %d, want 2", len(btns))
	}
	if btns[0].GetName() != "quick_reply" {
		t.Fatalf("button[0] = %q, want quick_reply", btns[0].GetName())
	}
	var qr map[string]string
	if err := json.Unmarshal([]byte(btns[0].GetButtonParamsJSON()), &qr); err != nil {
		t.Fatalf("unmarshal quick_reply: %v", err)
	}
	if qr["id"] != "!join" {
		t.Fatalf("quick_reply id = %q, want !join", qr["id"])
	}
	if btns[1].GetName() != "single_select" {
		t.Fatalf("button[1] = %q, want single_select", btns[1].GetName())
	}
}

func TestBuildCarouselAndNativeFlowV9Nodes(t *testing.T) {
	if _, err := BuildCarousel("Pick", "Body", "Footer", []Card{{Title: "Only one"}}); err == nil {
		t.Fatal("expected error for <2 carousel cards")
	}

	msg, err := BuildCarousel("Night Action", "Pick your target", "Mafia", []Card{
		{Title: "Seat #1 · Aarav", Body: "Alive", Buttons: []Button{QuickReplyButton("Kill Aarav", "!kill 1")}},
		{Title: "Seat #2 · Priya", Body: "Alive", Buttons: []Button{QuickReplyButton("Kill Priya", "!kill 2")}},
	})
	if err != nil {
		t.Fatalf("BuildCarousel: %v", err)
	}

	carousel := msg.GetInteractiveMessage().GetCarouselMessage()
	if carousel == nil {
		t.Fatal("expected CarouselMessage")
	}
	if len(carousel.GetCards()) != 2 {
		t.Fatalf("len(cards) = %d, want 2", len(carousel.GetCards()))
	}
	if carousel.GetCarouselCardType() != waE2E.InteractiveMessage_CarouselMessage_HSCROLL_CARDS {
		t.Fatalf("CarouselCardType = %v, want HSCROLL_CARDS", carousel.GetCarouselCardType())
	}

	for _, isGroup := range []bool{false, true} {
		nodes := AdditionalNodes(isGroup)
		if len(nodes) != 1 || nodes[0].Tag != "biz" {
			t.Fatalf("unexpected nodes (isGroup=%v): %+v", isGroup, nodes)
		}
		interactive := nodes[0].Content.([]waBinary.Node)[0]
		nf := interactive.Content.([]waBinary.Node)[0]
		if nf.Tag != "native_flow" || nf.Attrs["v"] != "9" || nf.Attrs["name"] != "mixed" {
			t.Fatalf("unexpected native_flow attrs: %+v", nf)
		}
	}
}

func TestSenderFallbackAndEchoTracking(t *testing.T) {
	wa := &fakeWAClient{failInteractive: true}
	sender := NewSender(wa, true)
	to := types.NewJID("12345", types.GroupServer)

	err := sender.SendCard(context.Background(), to, Card{
		Title:   "Voting",
		Body:    "Decide Priya's fate",
		Buttons: []Button{QuickReplyButton("Guilty", "!guilty"), QuickReplyButton("Not Guilty", "!notguilty")},
	})
	if err != nil {
		t.Fatalf("SendCard fallback failed: %v", err)
	}
	if len(wa.sent) != 1 {
		t.Fatalf("sent count = %d, want 1", len(wa.sent))
	}
	fallbackText := wa.sent[0].GetConversation()
	if !strings.Contains(fallbackText, "!guilty") || !strings.Contains(fallbackText, "!notguilty") {
		t.Fatalf("fallback missing command hints: %q", fallbackText)
	}
	if !sender.WasSentByBot("msg-1") {
		t.Fatal("expected sent message ID to be tracked")
	}

	// Carousel fallback
	err = sender.SendCarousel(context.Background(), to, "Nominate", "Pick a suspect", "Day 1", []Card{
		{Title: "Aarav", Body: "Seat #1", Buttons: []Button{QuickReplyButton("Nominate Aarav", "!nominate 1")}},
		{Title: "Priya", Body: "Seat #2", Buttons: []Button{QuickReplyButton("Nominate Priya", "!nominate 2")}},
	})
	if err != nil {
		t.Fatalf("SendCarousel fallback failed: %v", err)
	}
	carouselFallback := wa.sent[1].GetConversation()
	if !strings.Contains(carouselFallback, "!nominate 1") || !strings.Contains(carouselFallback, "!nominate 2") {
		t.Fatalf("carousel fallback missing hints: %q", carouselFallback)
	}
}

func TestUploadPNGCachingAndArtGeneration(t *testing.T) {
	banners := []BannerKind{
		BannerLobby, BannerNight, BannerDay, BannerTrial,
		BannerVoting, BannerMafiaWin, BannerVillageWin, BannerHelp,
	}
	for _, kind := range banners {
		raw, err := RenderBannerPNG(kind, "Phase Title", "Some subtitle here", "BADGE")
		if err != nil {
			t.Fatalf("RenderBannerPNG(%s): %v", kind, err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("decode banner PNG (%s): %v", kind, err)
		}
		if cfg.Width != cardWidth || cfg.Height != cardHeight {
			t.Fatalf("banner dimensions = %dx%d, want %dx%d", cfg.Width, cfg.Height, cardWidth, cardHeight)
		}
	}

	for _, role := range []models.Role{models.RoleMafia, models.RoleDoctor, models.RolePolice, models.RoleVillager} {
		raw, err := RenderRolePNG(role)
		if err != nil {
			t.Fatalf("RenderRolePNG(%s): %v", role, err)
		}
		if _, err := png.DecodeConfig(bytes.NewReader(raw)); err != nil {
			t.Fatalf("decode role PNG (%s): %v", role, err)
		}
	}

	seatRaw, err := RenderSeatPNG(2, "Priya Sharma", "Tap below to nominate", "", true)
	if err != nil {
		t.Fatalf("RenderSeatPNG: %v", err)
	}
	if _, err := png.DecodeConfig(bytes.NewReader(seatRaw)); err != nil {
		t.Fatalf("decode seat PNG: %v", err)
	}

	wa := &fakeWAClient{}
	sender := NewSender(wa, true)
	if _, err := sender.UploadPNG(context.Background(), "role:Mafia", seatRaw); err != nil {
		t.Fatalf("first UploadPNG: %v", err)
	}
	if _, err := sender.UploadPNG(context.Background(), "role:Mafia", seatRaw); err != nil {
		t.Fatalf("second UploadPNG: %v", err)
	}
	if wa.uploads != 1 {
		t.Fatalf("uploads = %d, want 1 (cached)", wa.uploads)
	}
}
