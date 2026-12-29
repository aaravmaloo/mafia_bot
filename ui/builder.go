package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

const (
	BrandPrefix   = "[mafia]"
	maxSentIDs    = 512
	maxImageCache = 128
)

type SelectRow struct {
	Header      string `json:"header,omitempty"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	ID          string `json:"id"`
}

type SelectSection struct {
	Title string      `json:"title"`
	Rows  []SelectRow `json:"rows"`
}

type Button struct {
	Name        string
	DisplayText string
	ID          string
	URL         string
	Sections    []SelectSection
}

func URLButton(displayText, targetURL string) Button {
	return Button{
		Name:        "cta_url",
		DisplayText: displayText,
		URL:         targetURL,
	}
}

func QuickReplyButton(displayText, id string) Button {
	return Button{
		Name:        "quick_reply",
		DisplayText: displayText,
		ID:          id,
	}
}

func SingleSelectButton(title string, sections []SelectSection) Button {
	return Button{
		Name:        "single_select",
		DisplayText: title,
		Sections:    sections,
	}
}

func (b Button) toProto() (*waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton, error) {
	var raw []byte
	var err error

	switch b.Name {
	case "cta_url":
		raw, err = json.Marshal(map[string]string{
			"display_text": b.DisplayText,
			"url":          b.URL,
			"merchant_url": b.URL,
		})
	case "quick_reply":
		raw, err = json.Marshal(map[string]string{
			"display_text": b.DisplayText,
			"id":           b.ID,
		})
	case "single_select":
		raw, err = json.Marshal(map[string]any{
			"title":    b.DisplayText,
			"sections": b.Sections,
		})
	default:
		return nil, fmt.Errorf("unsupported button type: %q", b.Name)
	}
	if err != nil {
		return nil, err
	}

	return &waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton{
		Name:             proto.String(b.Name),
		ButtonParamsJSON: proto.String(string(raw)),
	}, nil
}

type Card struct {
	Title    string
	Subtitle string
	Body     string
	Footer   string
	Image    *waE2E.ImageMessage
	Buttons  []Button
}

func formatBrandedTitle(title string) string {
	t := strings.TrimSpace(title)
	if t == "" {
		return BrandPrefix
	}
	if strings.HasPrefix(t, BrandPrefix) {
		return t
	}
	return BrandPrefix + " " + t
}

func formatBrandedText(text string) string {
	t := strings.TrimSpace(text)
	if strings.HasPrefix(t, BrandPrefix) {
		return t
	}
	return BrandPrefix + " " + t
}

func buildInteractiveInner(card Card, brandTitle bool) (*waE2E.InteractiveMessage, error) {
	title := strings.TrimSpace(card.Title)
	if brandTitle {
		title = formatBrandedTitle(title)
	}

	header := &waE2E.InteractiveMessage_Header{
		Title:              proto.String(title),
		HasMediaAttachment: proto.Bool(card.Image != nil),
	}
	if card.Subtitle != "" {
		header.Subtitle = proto.String(card.Subtitle)
	}
	if card.Image != nil {
		header.Media = &waE2E.InteractiveMessage_Header_ImageMessage{
			ImageMessage: card.Image,
		}
	}

	buttons := make([]*waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton, 0, len(card.Buttons))
	for _, b := range card.Buttons {
		pb, err := b.toProto()
		if err != nil {
			return nil, err
		}
		buttons = append(buttons, pb)
	}

	msg := &waE2E.InteractiveMessage{
		Header: header,
		Body: &waE2E.InteractiveMessage_Body{
			Text: proto.String(card.Body),
		},
		InteractiveMessage: &waE2E.InteractiveMessage_NativeFlowMessage_{
			NativeFlowMessage: &waE2E.InteractiveMessage_NativeFlowMessage{
				Buttons:        buttons,
				MessageVersion: proto.Int32(1),
			},
		},
	}
	if card.Footer != "" {
		msg.Footer = &waE2E.InteractiveMessage_Footer{
			Text: proto.String(card.Footer),
		}
	}
	return msg, nil
}

// BuildInteractiveCard creates a direct InteractiveMessage with optional media header and buttons.
func BuildInteractiveCard(card Card) (*waE2E.Message, error) {
	inner, err := buildInteractiveInner(card, true)
	if err != nil {
		return nil, err
	}
	return wrapInteractive(inner), nil
}

// BuildCarousel creates a horizontal multi-card InteractiveMessage carousel.
func BuildCarousel(title, body, footer string, cards []Card) (*waE2E.Message, error) {
	if len(cards) < 2 {
		return nil, errors.New("carousel requires at least 2 cards")
	}

	protoCards := make([]*waE2E.InteractiveMessage, 0, len(cards))
	for _, c := range cards {
		inner, err := buildInteractiveInner(c, false)
		if err != nil {
			return nil, err
		}
		protoCards = append(protoCards, inner)
	}

	root := &waE2E.InteractiveMessage{
		Header: &waE2E.InteractiveMessage_Header{
			Title:              proto.String(formatBrandedTitle(title)),
			HasMediaAttachment: proto.Bool(false),
		},
		Body: &waE2E.InteractiveMessage_Body{
			Text: proto.String(body),
		},
		InteractiveMessage: &waE2E.InteractiveMessage_CarouselMessage_{
			CarouselMessage: &waE2E.InteractiveMessage_CarouselMessage{
				Cards:            protoCards,
				MessageVersion:   proto.Int32(1),
				CarouselCardType: waE2E.InteractiveMessage_CarouselMessage_HSCROLL_CARDS.Enum(),
			},
		},
	}
	if footer != "" {
		root.Footer = &waE2E.InteractiveMessage_Footer{
			Text: proto.String(footer),
		}
	}
	return wrapInteractive(root), nil
}

func wrapInteractive(inner *waE2E.InteractiveMessage) *waE2E.Message {
	return &waE2E.Message{
		InteractiveMessage: inner,
	}
}

// AdditionalNodes returns the WhatsApp protocol stanza nodes required for native_flow interactive messages.
func AdditionalNodes(_ bool) []waBinary.Node {
	return []waBinary.Node{
		{
			Tag: "biz",
			Content: []waBinary.Node{
				{
					Tag: "interactive",
					Attrs: waBinary.Attrs{
						"type": "native_flow",
						"v":    "1",
					},
					Content: []waBinary.Node{
						{
							Tag: "native_flow",
							Attrs: waBinary.Attrs{
								"v":    "9",
								"name": "mixed",
							},
						},
					},
				},
			},
		},
	}
}

// BuildFallbackMessage renders a Card as a standard ImageMessage (if Image is set) or plain text message.
func BuildFallbackMessage(card Card) *waE2E.Message {
	parts := []string{"*" + formatBrandedTitle(card.Title) + "*"}
	if card.Subtitle != "" {
		parts = append(parts, card.Subtitle)
	}
	if card.Body != "" {
		parts = append(parts, card.Body)
	}

	var actionLines []string
	for _, b := range card.Buttons {
		switch b.Name {
		case "cta_url":
			if b.URL != "" {
				actionLines = append(actionLines, fmt.Sprintf("• %s: %s", b.DisplayText, b.URL))
			}
		case "quick_reply":
			if b.ID != "" {
				actionLines = append(actionLines, fmt.Sprintf("• %s → `%s`", b.DisplayText, b.ID))
			}
		case "single_select":
			for _, sec := range b.Sections {
				for _, row := range sec.Rows {
					actionLines = append(actionLines, fmt.Sprintf("• %s → `%s`", row.Title, row.ID))
				}
			}
		}
	}
	if len(actionLines) > 0 {
		parts = append(parts, strings.Join(actionLines, "\n"))
	}
	if card.Footer != "" {
		parts = append(parts, "_"+card.Footer+"_")
	}
	caption := strings.Join(parts, "\n\n")

	if card.Image != nil {
		img := proto.Clone(card.Image).(*waE2E.ImageMessage)
		img.Caption = proto.String(caption)
		return &waE2E.Message{ImageMessage: img}
	}
	return &waE2E.Message{Conversation: proto.String(caption)}
}

// BuildFallbackCarousel renders a multi-card carousel as a structured plain-text message with command hints.
func BuildFallbackCarousel(title, body, footer string, cards []Card) *waE2E.Message {
	parts := []string{"*" + formatBrandedTitle(title) + "*"}
	if strings.TrimSpace(body) != "" {
		parts = append(parts, strings.TrimSpace(body))
	}

	var cardLines []string
	for _, c := range cards {
		line := "*" + strings.TrimSpace(c.Title) + "*"
		if strings.TrimSpace(c.Body) != "" {
			line += " — " + strings.ReplaceAll(strings.TrimSpace(c.Body), "\n", " | ")
		}
		for _, b := range c.Buttons {
			if b.Name == "quick_reply" && b.ID != "" {
				line += fmt.Sprintf("\n  ↳ %s (`%s`)", b.DisplayText, b.ID)
			}
		}
		cardLines = append(cardLines, line)
	}
	if len(cardLines) > 0 {
		parts = append(parts, strings.Join(cardLines, "\n"))
	}
	if strings.TrimSpace(footer) != "" {
		parts = append(parts, "_"+strings.TrimSpace(footer)+"_")
	}
	return &waE2E.Message{Conversation: proto.String(strings.Join(parts, "\n\n"))}
}

type WAClient interface {
	SendMessage(ctx context.Context, to types.JID, message *waE2E.Message, extra ...whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error)
	Upload(ctx context.Context, plaintext []byte, appInfo whatsmeow.MediaType) (whatsmeow.UploadResponse, error)
}

type Sender struct {
	wa                 WAClient
	interactiveEnabled bool

	sentMu    sync.RWMutex
	sentIDs   map[types.MessageID]struct{}
	sentOrder []types.MessageID

	imgMu      sync.RWMutex
	imageCache map[string]*waE2E.ImageMessage
}

func NewSender(wa WAClient, interactiveEnabled bool) *Sender {
	return &Sender{
		wa:                 wa,
		interactiveEnabled: interactiveEnabled,
		sentIDs:            make(map[types.MessageID]struct{}, maxSentIDs),
		imageCache:         make(map[string]*waE2E.ImageMessage, 32),
	}
}

func (s *Sender) rememberSent(id types.MessageID) {
	if id == "" {
		return
	}
	s.sentMu.Lock()
	defer s.sentMu.Unlock()

	if _, exists := s.sentIDs[id]; exists {
		return
	}
	if len(s.sentOrder) >= maxSentIDs {
		oldest := s.sentOrder[0]
		s.sentOrder = s.sentOrder[1:]
		delete(s.sentIDs, oldest)
	}
	s.sentIDs[id] = struct{}{}
	s.sentOrder = append(s.sentOrder, id)
}

// WasSentByBot reports whether a WhatsApp message ID was sent by this bot instance.
func (s *Sender) WasSentByBot(id types.MessageID) bool {
	if id == "" {
		return false
	}
	s.sentMu.RLock()
	defer s.sentMu.RUnlock()
	_, ok := s.sentIDs[id]
	return ok
}

func (s *Sender) SendText(ctx context.Context, to types.JID, text string) error {
	body := strings.TrimSpace(text)
	if body == "" {
		return nil
	}
	resp, err := s.wa.SendMessage(ctx, to, &waE2E.Message{
		Conversation: proto.String(formatBrandedText(body)),
	})
	if err == nil {
		s.rememberSent(resp.ID)
	}
	return err
}

func (s *Sender) SendCard(ctx context.Context, to types.JID, card Card) error {
	if s.interactiveEnabled {
		msg, err := BuildInteractiveCard(card)
		if err == nil {
			nodes := AdditionalNodes(to.Server == types.GroupServer)
			resp, sendErr := s.wa.SendMessage(ctx, to, msg, whatsmeow.SendRequestExtra{
				AdditionalNodes: &nodes,
			})
			if sendErr == nil {
				s.rememberSent(resp.ID)
				return nil
			}
			log.Printf("interactive send failed for %s, falling back to standard message: %v", to, sendErr)
		} else {
			log.Printf("interactive build failed, falling back to standard message: %v", err)
		}
	}

	resp, err := s.wa.SendMessage(ctx, to, BuildFallbackMessage(card))
	if err == nil {
		s.rememberSent(resp.ID)
	}
	return err
}

func (s *Sender) SendCarousel(ctx context.Context, to types.JID, title, body, footer string, cards []Card) error {
	if len(cards) == 0 {
		return nil
	}
	if len(cards) == 1 {
		return s.SendCard(ctx, to, cards[0])
	}

	if s.interactiveEnabled {
		msg, err := BuildCarousel(title, body, footer, cards)
		if err == nil {
			nodes := AdditionalNodes(to.Server == types.GroupServer)
			resp, sendErr := s.wa.SendMessage(ctx, to, msg, whatsmeow.SendRequestExtra{
				AdditionalNodes: &nodes,
			})
			if sendErr == nil {
				s.rememberSent(resp.ID)
				return nil
			}
			log.Printf("carousel send failed for %s, falling back to standard message: %v", to, sendErr)
		} else {
			log.Printf("carousel build failed, falling back to standard message: %v", err)
		}
	}

	resp, err := s.wa.SendMessage(ctx, to, BuildFallbackCarousel(title, body, footer, cards))
	if err == nil {
		s.rememberSent(resp.ID)
	}
	return err
}

// UploadPNG uploads PNG bytes to WhatsApp media CDN and caches the resulting ImageMessage by key.
func (s *Sender) UploadPNG(ctx context.Context, cacheKey string, data []byte) (*waE2E.ImageMessage, error) {
	if len(data) == 0 {
		return nil, nil
	}
	if cacheKey != "" {
		s.imgMu.RLock()
		if cached, ok := s.imageCache[cacheKey]; ok {
			s.imgMu.RUnlock()
			return proto.Clone(cached).(*waE2E.ImageMessage), nil
		}
		s.imgMu.RUnlock()
	}

	uploaded, err := s.wa.Upload(ctx, data, whatsmeow.MediaImage)
	if err != nil {
		return nil, fmt.Errorf("upload png to whatsapp: %w", err)
	}

	img := &waE2E.ImageMessage{
		Mimetype:      proto.String("image/png"),
		URL:           proto.String(uploaded.URL),
		DirectPath:    proto.String(uploaded.DirectPath),
		MediaKey:      uploaded.MediaKey,
		FileEncSHA256: uploaded.FileEncSHA256,
		FileSHA256:    uploaded.FileSHA256,
		FileLength:    proto.Uint64(uploaded.FileLength),
		Width:         proto.Uint32(cardWidth),
		Height:        proto.Uint32(cardHeight),
	}

	if cacheKey != "" {
		s.imgMu.Lock()
		if len(s.imageCache) >= maxImageCache {
			s.imageCache = make(map[string]*waE2E.ImageMessage, 32)
		}
		s.imageCache[cacheKey] = proto.Clone(img).(*waE2E.ImageMessage)
		s.imgMu.Unlock()
	}

	return img, nil
}
