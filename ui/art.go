package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
	"sync"
	"unicode"

	"mafia-bot/models"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	cardWidth  = 800
	cardHeight = 420
)

type BannerKind string

const (
	BannerLobby      BannerKind = "lobby"
	BannerNight      BannerKind = "night"
	BannerDay        BannerKind = "day"
	BannerTrial      BannerKind = "trial"
	BannerVoting     BannerKind = "voting"
	BannerMafiaWin   BannerKind = "mafia_win"
	BannerVillageWin BannerKind = "village_win"
	BannerHelp       BannerKind = "help"
)

type palette struct {
	bgTop    color.RGBA
	bgBottom color.RGBA
	accent   color.RGBA
	accent2  color.RGBA
	muted    color.RGBA
}

var (
	fontsOnce   sync.Once
	boldFont    *opentype.Font
	regularFont *opentype.Font
	fontLoadErr error
)

func loadFonts() error {
	fontsOnce.Do(func() {
		boldFont, fontLoadErr = opentype.Parse(gobold.TTF)
		if fontLoadErr != nil {
			return
		}
		regularFont, fontLoadErr = opentype.Parse(goregular.TTF)
	})
	return fontLoadErr
}

func makeFace(f *opentype.Font, size float64) (font.Face, error) {
	return opentype.NewFace(f, &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: font.HintingFull,
	})
}

func bannerPalette(kind BannerKind) palette {
	switch kind {
	case BannerNight:
		return palette{
			bgTop:    color.RGBA{12, 16, 36, 255},
			bgBottom: color.RGBA{22, 26, 56, 255},
			accent:   color.RGBA{129, 140, 248, 255},
			accent2:  color.RGBA{56, 189, 248, 255},
			muted:    color.RGBA{148, 163, 184, 255},
		}
	case BannerDay:
		return palette{
			bgTop:    color.RGBA{36, 24, 14, 255},
			bgBottom: color.RGBA{18, 16, 22, 255},
			accent:   color.RGBA{251, 191, 36, 255},
			accent2:  color.RGBA{249, 115, 22, 255},
			muted:    color.RGBA{214, 211, 209, 255},
		}
	case BannerTrial:
		return palette{
			bgTop:    color.RGBA{38, 16, 16, 255},
			bgBottom: color.RGBA{20, 14, 20, 255},
			accent:   color.RGBA{249, 115, 22, 255},
			accent2:  color.RGBA{239, 68, 68, 255},
			muted:    color.RGBA{214, 211, 209, 255},
		}
	case BannerVoting:
		return palette{
			bgTop:    color.RGBA{32, 12, 20, 255},
			bgBottom: color.RGBA{16, 14, 24, 255},
			accent:   color.RGBA{244, 63, 94, 255},
			accent2:  color.RGBA{34, 197, 94, 255},
			muted:    color.RGBA{203, 213, 225, 255},
		}
	case BannerMafiaWin:
		return palette{
			bgTop:    color.RGBA{52, 8, 16, 255},
			bgBottom: color.RGBA{16, 8, 14, 255},
			accent:   color.RGBA{239, 68, 68, 255},
			accent2:  color.RGBA{185, 28, 28, 255},
			muted:    color.RGBA{252, 165, 165, 255},
		}
	case BannerVillageWin:
		return palette{
			bgTop:    color.RGBA{10, 38, 28, 255},
			bgBottom: color.RGBA{12, 20, 24, 255},
			accent:   color.RGBA{52, 211, 153, 255},
			accent2:  color.RGBA{251, 191, 36, 255},
			muted:    color.RGBA{167, 243, 208, 255},
		}
	case BannerHelp:
		return palette{
			bgTop:    color.RGBA{15, 23, 42, 255},
			bgBottom: color.RGBA{17, 24, 39, 255},
			accent:   color.RGBA{56, 189, 248, 255},
			accent2:  color.RGBA{99, 102, 241, 255},
			muted:    color.RGBA{148, 163, 184, 255},
		}
	default: // BannerLobby
		return palette{
			bgTop:    color.RGBA{24, 16, 44, 255},
			bgBottom: color.RGBA{14, 14, 26, 255},
			accent:   color.RGBA{168, 85, 247, 255},
			accent2:  color.RGBA{236, 72, 153, 255},
			muted:    color.RGBA{196, 181, 253, 255},
		}
	}
}

func rolePalette(role models.Role) palette {
	switch role {
	case models.RoleMafia:
		return palette{
			bgTop:    color.RGBA{48, 10, 18, 255},
			bgBottom: color.RGBA{16, 10, 16, 255},
			accent:   color.RGBA{239, 68, 68, 255},
			accent2:  color.RGBA{244, 63, 94, 255},
			muted:    color.RGBA{252, 165, 165, 255},
		}
	case models.RoleDoctor:
		return palette{
			bgTop:    color.RGBA{10, 38, 30, 255},
			bgBottom: color.RGBA{12, 20, 24, 255},
			accent:   color.RGBA{16, 185, 129, 255},
			accent2:  color.RGBA{52, 211, 153, 255},
			muted:    color.RGBA{167, 243, 208, 255},
		}
	case models.RolePolice:
		return palette{
			bgTop:    color.RGBA{12, 26, 52, 255},
			bgBottom: color.RGBA{12, 16, 30, 255},
			accent:   color.RGBA{59, 130, 246, 255},
			accent2:  color.RGBA{56, 189, 248, 255},
			muted:    color.RGBA{147, 197, 253, 255},
		}
	default: // Villager
		return palette{
			bgTop:    color.RGBA{38, 28, 14, 255},
			bgBottom: color.RGBA{18, 16, 22, 255},
			accent:   color.RGBA{245, 158, 11, 255},
			accent2:  color.RGBA{251, 191, 36, 255},
			muted:    color.RGBA{253, 230, 138, 255},
		}
	}
}

var seatAccentColors = []color.RGBA{
	{99, 102, 241, 255},  // Indigo
	{236, 72, 153, 255},  // Pink
	{20, 184, 166, 255},  // Teal
	{245, 158, 11, 255},  // Amber
	{56, 189, 248, 255},  // Sky
	{168, 85, 247, 255},  // Purple
	{34, 197, 94, 255},   // Emerald
	{249, 115, 22, 255},  // Orange
}

// RenderBannerPNG renders an 800x420 PNG header banner for a game phase or announcement.
func RenderBannerPNG(kind BannerKind, title, subtitle, badge string) ([]byte, error) {
	if err := loadFonts(); err != nil {
		return nil, err
	}

	pal := bannerPalette(kind)
	img := newCanvas(pal)
	drawBannerEmblem(img, kind, pal)

	if err := drawBadgePill(img, 60, 56, strings.ToUpper(strings.TrimSpace(badge)), pal.accent); err != nil {
		return nil, err
	}

	titleFace, err := makeFace(boldFont, 54)
	if err != nil {
		return nil, err
	}
	subFace, err := makeFace(regularFont, 26)
	if err != nil {
		return nil, err
	}
	brandFace, err := makeFace(boldFont, 18)
	if err != nil {
		return nil, err
	}

	drawLeftText(img, 60, 210, truncateASCII(title, 20), color.RGBA{248, 250, 252, 255}, titleFace)
	if strings.TrimSpace(subtitle) != "" {
		drawLeftText(img, 60, 262, truncateASCII(subtitle, 40), pal.muted, subFace)
	}
	drawLeftText(img, 60, 368, "MAFIA FOR WHATSAPP", withAlpha(pal.muted, 150), brandFace)

	return encodePNG(img)
}

// RenderRolePNG renders an 800x420 PNG artwork header for a Mafia role.
func RenderRolePNG(role models.Role) ([]byte, error) {
	if err := loadFonts(); err != nil {
		return nil, err
	}

	pal := rolePalette(role)
	img := newCanvas(pal)
	drawRoleEmblem(img, role, pal)

	teamBadge := "TOWN"
	tagline := "Find the Mafia and survive the night"
	switch role {
	case models.RoleMafia:
		teamBadge = "MAFIA SYNDICATE"
		tagline = "Eliminate the village under cover of night"
	case models.RoleDoctor:
		teamBadge = "TOWN · PROTECTOR"
		tagline = "Shield one player each night from attack"
	case models.RolePolice:
		teamBadge = "TOWN · INVESTIGATOR"
		tagline = "Check one suspect each night for Mafia"
	case models.RoleVillager:
		teamBadge = "TOWN · CITIZEN"
		tagline = "Read the room and vote out the Mafia"
	}

	if err := drawBadgePill(img, 60, 56, teamBadge, pal.accent); err != nil {
		return nil, err
	}

	titleFace, err := makeFace(boldFont, 62)
	if err != nil {
		return nil, err
	}
	subFace, err := makeFace(regularFont, 24)
	if err != nil {
		return nil, err
	}
	brandFace, err := makeFace(boldFont, 18)
	if err != nil {
		return nil, err
	}

	drawLeftText(img, 60, 215, strings.ToUpper(string(role)), color.RGBA{248, 250, 252, 255}, titleFace)
	drawLeftText(img, 60, 266, tagline, pal.muted, subFace)
	drawLeftText(img, 60, 368, "SECRET ROLE CARD", withAlpha(pal.muted, 150), brandFace)

	return encodePNG(img)
}

// RenderSeatPNG renders an 800x420 PNG card for a player seat in target-picker and reveal carousels.
func RenderSeatPNG(seat int, name, subtitle, badge string, alive bool) ([]byte, error) {
	if err := loadFonts(); err != nil {
		return nil, err
	}

	accent := seatAccentColors[(max(1, seat)-1)%len(seatAccentColors)]
	pal := palette{
		bgTop:    color.RGBA{18, 22, 36, 255},
		bgBottom: color.RGBA{11, 13, 22, 255},
		accent:   accent,
		accent2:  accent,
		muted:    color.RGBA{148, 163, 184, 255},
	}
	if !alive {
		pal.bgTop = color.RGBA{28, 18, 22, 255}
		pal.bgBottom = color.RGBA{14, 12, 16, 255}
		pal.accent = color.RGBA{120, 113, 108, 255}
	}

	img := newCanvas(pal)

	// Circular monogram avatar on the right side
	cx, cy, r := 630, 210, 96
	fillCircle(img, cx, cy, r+8, withAlpha(pal.accent, 60))
	fillCircle(img, cx, cy, r, pal.accent)
	fillCircle(img, cx, cy, r-6, color.RGBA{20, 24, 38, 255})

	monoFace, err := makeFace(boldFont, 64)
	if err != nil {
		return nil, err
	}
	drawCenteredText(img, cx, cy+22, initialsFor(name), color.RGBA{248, 250, 252, 255}, monoFace)

	if !alive {
		drawThickLine(img, cx-66, cy-66, cx+66, cy+66, 8, color.RGBA{239, 68, 68, 230})
	}

	pillText := strings.TrimSpace(badge)
	if pillText == "" {
		if alive {
			pillText = fmt.Sprintf("SEAT #%d · ALIVE", seat)
		} else {
			pillText = fmt.Sprintf("SEAT #%d · ELIMINATED", seat)
		}
	}
	if err := drawBadgePill(img, 60, 56, strings.ToUpper(pillText), pal.accent); err != nil {
		return nil, err
	}

	nameFace, err := makeFace(boldFont, 50)
	if err != nil {
		return nil, err
	}
	subFace, err := makeFace(regularFont, 25)
	if err != nil {
		return nil, err
	}
	seatFace, err := makeFace(boldFont, 18)
	if err != nil {
		return nil, err
	}

	drawLeftText(img, 60, 210, truncateASCII(name, 16), color.RGBA{248, 250, 252, 255}, nameFace)
	if strings.TrimSpace(subtitle) != "" {
		drawLeftText(img, 60, 260, truncateASCII(subtitle, 32), pal.muted, subFace)
	}
	drawLeftText(img, 60, 368, fmt.Sprintf("PLAYER SEAT #%d", seat), withAlpha(pal.muted, 160), seatFace)

	return encodePNG(img)
}

func newCanvas(pal palette) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, cardWidth, cardHeight))

	// Vertical gradient background + subtle radial highlight in upper-right
	glowX, glowY := float64(cardWidth)*0.80, float64(cardHeight)*0.30
	maxDist := 420.0
	for y := 0; y < cardHeight; y++ {
		t := float64(y) / float64(cardHeight-1)
		baseR := lerp(float64(pal.bgTop.R), float64(pal.bgBottom.R), t)
		baseG := lerp(float64(pal.bgTop.G), float64(pal.bgBottom.G), t)
		baseB := lerp(float64(pal.bgTop.B), float64(pal.bgBottom.B), t)

		for x := 0; x < cardWidth; x++ {
			dx := float64(x) - glowX
			dy := float64(y) - glowY
			dist := math.Sqrt(dx*dx + dy*dy)
			glow := 0.0
			if dist < maxDist {
				u := 1.0 - dist/maxDist
				glow = u * u * 0.24
			}
			r := clampByte(lerp(baseR, float64(pal.accent.R), glow))
			g := clampByte(lerp(baseG, float64(pal.accent.G), glow))
			b := clampByte(lerp(baseB, float64(pal.accent.B), glow))
			img.SetRGBA(x, y, color.RGBA{r, g, b, 255})
		}
	}

	// Crisp left accent rail
	fillRect(img, 0, 0, 14, cardHeight, pal.accent)

	// Subtle bottom divider line
	fillRect(img, 60, 322, cardWidth-60, 324, withAlpha(pal.accent, 65))
	return img
}

func drawBannerEmblem(img *image.RGBA, kind BannerKind, pal palette) {
	cx, cy := 640, 196
	switch kind {
	case BannerNight:
		// Crescent moon + small stars
		fillCircle(img, cx, cy, 74, withAlpha(pal.accent, 210))
		fillCircle(img, cx+28, cy-18, 64, pal.bgTop)
		fillCircle(img, cx-95, cy-70, 5, pal.accent2)
		fillCircle(img, cx+82, cy-80, 4, color.RGBA{248, 250, 252, 220})
		fillCircle(img, cx+95, cy+45, 5, pal.accent2)
	case BannerDay:
		// Sun disc + subtle rays
		fillCircle(img, cx, cy, 88, withAlpha(pal.accent, 45))
		fillCircle(img, cx, cy, 64, withAlpha(pal.accent, 220))
		fillCircle(img, cx, cy, 46, pal.accent2)
	case BannerTrial, BannerVoting:
		// Scales / verdict rings
		fillCircle(img, cx, cy, 82, withAlpha(pal.accent, 45))
		fillCircle(img, cx-38, cy+16, 30, withAlpha(pal.accent, 210))
		fillCircle(img, cx+38, cy+16, 30, withAlpha(pal.accent2, 210))
		fillRect(img, cx-54, cy-36, cx+54, cy-26, color.RGBA{248, 250, 252, 220})
		fillRect(img, cx-5, cy-58, cx+5, cy+58, color.RGBA{248, 250, 252, 220})
	case BannerMafiaWin:
		// Target reticle
		fillCircle(img, cx, cy, 82, withAlpha(pal.accent, 55))
		drawRing(img, cx, cy, 68, 8, pal.accent)
		drawRing(img, cx, cy, 34, 6, pal.accent)
		fillRect(img, cx-88, cy-3, cx+88, cy+3, pal.accent)
		fillRect(img, cx-3, cy-88, cx+3, cy+88, pal.accent)
	case BannerVillageWin:
		// Shield / trophy circles
		fillCircle(img, cx, cy, 86, withAlpha(pal.accent, 50))
		drawRing(img, cx, cy, 66, 10, pal.accent)
		fillCircle(img, cx, cy, 36, pal.accent2)
	default:
		// Overlapping theater-style circles
		fillCircle(img, cx-26, cy-10, 56, withAlpha(pal.accent, 175))
		fillCircle(img, cx+32, cy+18, 56, withAlpha(pal.accent2, 165))
	}
}

func drawRoleEmblem(img *image.RGBA, role models.Role, pal palette) {
	cx, cy := 640, 198
	fillCircle(img, cx, cy, 92, withAlpha(pal.accent, 40))
	drawRing(img, cx, cy, 80, 6, withAlpha(pal.accent, 180))

	switch role {
	case models.RoleMafia:
		drawRing(img, cx, cy, 46, 6, pal.accent)
		fillCircle(img, cx, cy, 12, pal.accent)
		fillRect(img, cx-66, cy-3, cx+66, cy+3, pal.accent)
		fillRect(img, cx-3, cy-66, cx+3, cy+66, pal.accent)
	case models.RoleDoctor:
		fillRect(img, cx-48, cy-16, cx+48, cy+16, pal.accent)
		fillRect(img, cx-16, cy-48, cx+16, cy+48, pal.accent)
	case models.RolePolice:
		// Magnifier lens + handle
		drawRing(img, cx-12, cy-12, 38, 9, pal.accent)
		drawThickLine(img, cx+16, cy+16, cx+52, cy+52, 12, pal.accent2)
	default:
		// Lantern / beacon diamond
		fillCircle(img, cx, cy, 38, pal.accent)
		fillCircle(img, cx, cy, 18, color.RGBA{255, 251, 235, 255})
	}
}

func drawBadgePill(img *image.RGBA, x, y int, text string, accent color.RGBA) error {
	if text == "" {
		return nil
	}
	face, err := makeFace(boldFont, 18)
	if err != nil {
		return err
	}
	w := font.MeasureString(face, text).Ceil() + 34
	h := 36
	fillRoundedRect(img, x, y, w, h, 18, withAlpha(accent, 48))
	drawRoundedBorder(img, x, y, w, h, 18, withAlpha(accent, 210))
	drawLeftText(img, x+17, y+24, text, color.RGBA{248, 250, 252, 255}, face)
	return nil
}

func drawLeftText(img *image.RGBA, x, y int, s string, c color.RGBA, face font.Face) {
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(c),
		Face: face,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(s)
}

func drawCenteredText(img *image.RGBA, cx, y int, s string, c color.RGBA, face font.Face) {
	w := font.MeasureString(face, s).Ceil()
	drawLeftText(img, cx-w/2, y, s, c, face)
}

func initialsFor(name string) string {
	parts := strings.Fields(strings.TrimSpace(name))
	var out []rune
	for _, p := range parts {
		for _, r := range p {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				out = append(out, unicode.ToUpper(r))
				break
			}
		}
		if len(out) == 2 {
			break
		}
	}
	if len(out) == 0 {
		return "?"
	}
	return string(out)
}

func truncateASCII(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	// Keep printable Latin/ASCII characters cleanly supported by GoFont.
	var cleaned []rune
	for _, r := range s {
		if r >= 0x20 && r <= 0x024F || r == '·' || r == '—' || r == '–' {
			cleaned = append(cleaned, r)
		}
	}
	s = strings.TrimSpace(string(cleaned))
	if s == "" {
		return "Player"
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes <= 1 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-1]) + "…"
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func fillRect(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	for y := max(0, y0); y < min(cardHeight, y1); y++ {
		for x := max(0, x0); x < min(cardWidth, x1); x++ {
			blendPixel(img, x, y, c)
		}
	}
}

func fillCircle(img *image.RGBA, cx, cy, r int, c color.RGBA) {
	r2 := float64(r * r)
	for y := max(0, cy-r-1); y <= min(cardHeight-1, cy+r+1); y++ {
		for x := max(0, cx-r-1); x <= min(cardWidth-1, cx+r+1); x++ {
			dx := float64(x - cx)
			dy := float64(y - cy)
			if dx*dx+dy*dy <= r2 {
				blendPixel(img, x, y, c)
			}
		}
	}
}

func drawRing(img *image.RGBA, cx, cy, r, thickness int, c color.RGBA) {
	outer := float64(r)
	inner := float64(max(0, r-thickness))
	outer2 := outer * outer
	inner2 := inner * inner
	for y := max(0, cy-r-1); y <= min(cardHeight-1, cy+r+1); y++ {
		for x := max(0, cx-r-1); x <= min(cardWidth-1, cx+r+1); x++ {
			dx := float64(x - cx)
			dy := float64(y - cy)
			d2 := dx*dx + dy*dy
			if d2 <= outer2 && d2 >= inner2 {
				blendPixel(img, x, y, c)
			}
		}
	}
}

func drawThickLine(img *image.RGBA, x0, y0, x1, y1, width int, c color.RGBA) {
	steps := int(math.Hypot(float64(x1-x0), float64(y1-y0))) + 1
	rad := max(1, width/2)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(max(1, steps))
		x := int(math.Round(lerp(float64(x0), float64(x1), t)))
		y := int(math.Round(lerp(float64(y0), float64(y1), t)))
		fillCircle(img, x, y, rad, c)
	}
}

func fillRoundedRect(img *image.RGBA, x, y, w, h, r int, c color.RGBA) {
	for py := y; py < y+h; py++ {
		for px := x; px < x+w; px++ {
			if inRoundedRect(px-x, py-y, w, h, r) {
				blendPixel(img, px, py, c)
			}
		}
	}
}

func drawRoundedBorder(img *image.RGBA, x, y, w, h, r int, c color.RGBA) {
	for py := y; py < y+h; py++ {
		for px := x; px < x+w; px++ {
			if inRoundedRect(px-x, py-y, w, h, r) && !inRoundedRect(px-x-2, py-y-2, w-4, h-4, max(0, r-2)) {
				blendPixel(img, px, py, c)
			}
		}
	}
}

func inRoundedRect(x, y, w, h, r int) bool {
	if x < 0 || y < 0 || x >= w || y >= h {
		return false
	}
	if x >= r && x < w-r {
		return true
	}
	if y >= r && y < h-r {
		return true
	}
	var cx, cy int
	if x < r {
		cx = r
	} else {
		cx = w - r - 1
	}
	if y < r {
		cy = r
	} else {
		cy = h - r - 1
	}
	dx := x - cx
	dy := y - cy
	return dx*dx+dy*dy <= r*r
}

func blendPixel(img *image.RGBA, x, y int, src color.RGBA) {
	if x < 0 || y < 0 || x >= cardWidth || y >= cardHeight {
		return
	}
	if src.A == 255 {
		img.SetRGBA(x, y, src)
		return
	}
	if src.A == 0 {
		return
	}
	dst := img.RGBAAt(x, y)
	a := float64(src.A) / 255.0
	inv := 1.0 - a
	img.SetRGBA(x, y, color.RGBA{
		R: clampByte(float64(src.R)*a + float64(dst.R)*inv),
		G: clampByte(float64(src.G)*a + float64(dst.G)*inv),
		B: clampByte(float64(src.B)*a + float64(dst.B)*inv),
		A: 255,
	})
}

func withAlpha(c color.RGBA, a uint8) color.RGBA {
	c.A = a
	return c
}

func lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func clampByte(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(math.Round(v))
}
