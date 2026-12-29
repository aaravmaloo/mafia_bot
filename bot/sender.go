package bot

import (
	"context"
	"log"
	"strings"

	"mafia-bot/ui"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
)

type Sender struct {
	client *whatsmeow.Client
	ui     *ui.Sender
}

func NewSender(client *whatsmeow.Client, interactiveUI bool) *Sender {
	return &Sender{
		client: client,
		ui:     ui.NewSender(client, interactiveUI),
	}
}

func (s *Sender) WasSentByBot(id types.MessageID) bool {
	return s.ui.WasSentByBot(id)
}

func (s *Sender) SendGroup(ctx context.Context, groupJID types.JID, text string) error {
	log.Printf("send group chat=%s text=%q", groupJID, strings.TrimSpace(text))
	return s.ui.SendText(ctx, groupJID, text)
}

func (s *Sender) SendDM(ctx context.Context, userJID types.JID, text string) error {
	log.Printf("send dm user=%s text=%q", userJID, strings.TrimSpace(text))
	return s.ui.SendText(ctx, userJID, text)
}

func (s *Sender) SendGroupCard(ctx context.Context, groupJID types.JID, card ui.Card) error {
	log.Printf("send group card chat=%s title=%q buttons=%d", groupJID, card.Title, len(card.Buttons))
	return s.ui.SendCard(ctx, groupJID, card)
}

func (s *Sender) SendDMCard(ctx context.Context, userJID types.JID, card ui.Card) error {
	log.Printf("send dm card user=%s title=%q buttons=%d", userJID, card.Title, len(card.Buttons))
	return s.ui.SendCard(ctx, userJID, card)
}

func (s *Sender) SendGroupCarousel(ctx context.Context, groupJID types.JID, title, body, footer string, cards []ui.Card) error {
	log.Printf("send group carousel chat=%s title=%q cards=%d", groupJID, title, len(cards))
	return s.ui.SendCarousel(ctx, groupJID, title, body, footer, cards)
}

func (s *Sender) SendDMCarousel(ctx context.Context, userJID types.JID, title, body, footer string, cards []ui.Card) error {
	log.Printf("send dm carousel user=%s title=%q cards=%d", userJID, title, len(cards))
	return s.ui.SendCarousel(ctx, userJID, title, body, footer, cards)
}

func (s *Sender) UploadPNG(ctx context.Context, cacheKey string, data []byte) (*waE2E.ImageMessage, error) {
	return s.ui.UploadPNG(ctx, cacheKey, data)
}

func (s *Sender) DeleteMsg(ctx context.Context, chatJID, senderJID types.JID, messageID types.MessageID) error {
	log.Printf("delete message chat=%s sender=%s id=%s", chatJID, senderJID, messageID)
	resp, err := s.client.SendMessage(ctx, chatJID, s.client.BuildRevoke(chatJID, senderJID, messageID))
	if err != nil {
		log.Printf("delete failed chat=%s sender=%s id=%s err=%v", chatJID, senderJID, messageID, err)
	} else {
		log.Printf("delete sent chat=%s sender=%s id=%s server_id=%d ts=%s", chatJID, senderJID, messageID, resp.ServerID, resp.Timestamp)
	}
	return err
}
