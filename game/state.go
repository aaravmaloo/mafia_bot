package game

import (
	"errors"
	"fmt"
	"math/rand"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"mafia-bot/models"

	"go.mau.fi/whatsmeow/types"
)

var ErrGameAlreadyExists = errors.New("game already exists in this group")

type Registry struct {
	mu          sync.RWMutex
	games       map[string]*GameState
	botSettings map[string]bool
}

type NominationTally struct {
	Target *models.Player
	Count  int
}

type GameState struct {
	mu           sync.RWMutex
	transitionMu sync.Mutex

	Game      models.Game
	Round     int
	Players   map[string]*models.Player
	joinOrder []string
	botsOn    bool
	botSeq    int

	MafiaVotes    map[string]string
	DoctorSaves   map[string]string
	PoliceChecks  map[string]string
	LastSelfSaved map[string]bool

	Nominations          map[string]string
	SkipVotes            map[string]bool
	NominationWindowOpen bool
	TrialTarget          string
	TrialVotes           map[string]bool

	timer         *time.Timer
	warnTimer     *time.Timer
	timerToken    uint64
	phaseDeadline time.Time
	random        *rand.Rand
}

func NewRegistry() *Registry {
	return &Registry{
		games:       make(map[string]*GameState),
		botSettings: make(map[string]bool),
	}
}

func (r *Registry) Create(groupJID, hostJID types.JID) (*GameState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	key := NormalizeJID(groupJID)
	if _, exists := r.games[key]; exists {
		return nil, ErrGameAlreadyExists
	}

	state := NewGameState(groupJID, hostJID)
	state.botsOn = r.botSettings[key]
	r.games[key] = state
	return state, nil
}

func (r *Registry) Get(groupJID types.JID) *GameState {
	return r.GetByKey(NormalizeJID(groupJID))
}

func (r *Registry) GetByKey(groupKey string) *GameState {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.games[groupKey]
}

func (r *Registry) Delete(groupJID types.JID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.games, NormalizeJID(groupJID))
}

func (r *Registry) FindByPlayer(playerJID types.JID) *GameState {
	playerKey := NormalizeJID(playerJID)

	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, state := range r.games {
		if state.HasPlayerKey(playerKey) {
			return state
		}
	}

	return nil
}

func (r *Registry) FindByAnyPlayer(playerJIDs ...types.JID) *GameState {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, state := range r.games {
		if state.HasPlayerAny(playerJIDs...) {
			return state
		}
	}

	return nil
}

func (r *Registry) SetBotsEnabled(groupJID types.JID, enabled bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.botSettings[NormalizeJID(groupJID)] = enabled
}

func (r *Registry) BotsEnabled(groupJID types.JID) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.botSettings[NormalizeJID(groupJID)]
}

func NewGameState(groupJID, hostJID types.JID) *GameState {
	return &GameState{
		Game: models.Game{
			GroupJID: groupJID.ToNonAD(),
			HostJID:  hostJID.ToNonAD(),
			Phase:    models.PhaseLobby,
		},
		Players:       make(map[string]*models.Player),
		MafiaVotes:    make(map[string]string),
		DoctorSaves:   make(map[string]string),
		PoliceChecks:  make(map[string]string),
		LastSelfSaved: make(map[string]bool),
		Nominations:   make(map[string]string),
		SkipVotes:     make(map[string]bool),
		TrialVotes:    make(map[string]bool),
		random:        rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

func NormalizeJID(jid types.JID) string {
	return jid.ToNonAD().String()
}

func (g *GameState) HostKey() string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return NormalizeJID(g.Game.HostJID)
}

func (g *GameState) HostPlayer() *models.Player {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.Players[NormalizeJID(g.Game.HostJID)]
}

func (g *GameState) GroupKey() string {
	return NormalizeJID(g.Game.GroupJID)
}

func (g *GameState) LockTransition() {
	g.transitionMu.Lock()
}

func (g *GameState) UnlockTransition() {
	g.transitionMu.Unlock()
}

func (g *GameState) Phase() models.Phase {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.Game.Phase
}

func (g *GameState) SetPhase(phase models.Phase) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.Game.Phase = phase
}

func (g *GameState) CurrentRound() int {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.Round
}

func (g *GameState) GetTrialTarget() string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.TrialTarget
}

func (g *GameState) SetBotsEnabled(enabled bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.botsOn = enabled
}

func (g *GameState) BotsEnabled() bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.botsOn
}

// AddPlayer seats a human player in the lobby. The boolean reports whether this is a new seat.
func (g *GameState) AddPlayer(jid types.JID, name string) (*models.Player, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()

	key := NormalizeJID(jid)
	if existing, ok := g.Players[key]; ok {
		if strings.TrimSpace(name) != "" {
			existing.Name = strings.TrimSpace(name)
		}
		return existing, false
	}

	player := &models.Player{
		Seat:  len(g.joinOrder) + 1,
		JID:   jid.ToNonAD(),
		Name:  fallbackName(name, jid),
		Alive: true,
		Phone: jid.User,
		Role:  models.RoleVillager,
	}
	g.Players[key] = player
	g.joinOrder = append(g.joinOrder, key)
	return player, true
}

// RemovePlayer removes a player during the lobby phase, renumbers seats, and transfers host if needed.
func (g *GameState) RemovePlayer(jid types.JID) (removed *models.Player, newHost *models.Player, empty bool, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.Game.Phase != models.PhaseLobby {
		return nil, nil, false, errors.New("you can only leave during the lobby phase")
	}

	key := NormalizeJID(jid)
	player, ok := g.Players[key]
	if !ok {
		return nil, nil, false, errors.New("you aren't in the lobby")
	}

	delete(g.Players, key)
	nextOrder := make([]string, 0, len(g.joinOrder)-1)
	for _, existingKey := range g.joinOrder {
		if existingKey != key {
			nextOrder = append(nextOrder, existingKey)
		}
	}
	g.joinOrder = nextOrder
	g.renumberSeatsLocked()

	hasHuman := false
	for _, k := range g.joinOrder {
		if p := g.Players[k]; p != nil && !p.IsBot {
			hasHuman = true
			if NormalizeJID(g.Game.HostJID) == key {
				g.Game.HostJID = p.JID
				newHost = p
			}
			break
		}
	}

	return player, newHost, !hasHuman, nil
}

func (g *GameState) AddBot(name string) *models.Player {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.botSeq++
	jid := types.JID{
		User:   fmt.Sprintf("bot-%02d", g.botSeq),
		Server: "bot.local",
	}
	key := NormalizeJID(jid)
	player := &models.Player{
		Seat:  len(g.joinOrder) + 1,
		JID:   jid,
		Name:  strings.TrimSpace(name),
		Alive: true,
		Phone: jid.User,
		Role:  models.RoleVillager,
		IsBot: true,
	}
	if player.Name == "" {
		player.Name = fmt.Sprintf("Bot %d", g.botSeq)
	}
	g.Players[key] = player
	g.joinOrder = append(g.joinOrder, key)
	return player
}

func (g *GameState) renumberSeatsLocked() {
	for i, key := range g.joinOrder {
		if p := g.Players[key]; p != nil {
			p.Seat = i + 1
		}
	}
}

func (g *GameState) HasPlayer(jid types.JID) bool {
	return g.HasPlayerKey(NormalizeJID(jid))
}

func (g *GameState) HasPlayerAny(jids ...types.JID) bool {
	g.mu.RLock()
	defer g.mu.RUnlock()

	for _, jid := range jids {
		if jid.IsEmpty() {
			continue
		}
		if _, ok := g.Players[NormalizeJID(jid)]; ok {
			return true
		}
	}
	return false
}

func (g *GameState) HasPlayerKey(key string) bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	_, ok := g.Players[key]
	return ok
}

func (g *GameState) GetPlayer(jid types.JID) *models.Player {
	return g.GetPlayerByKey(NormalizeJID(jid))
}

func (g *GameState) GetPlayerAny(jids ...types.JID) *models.Player {
	g.mu.RLock()
	defer g.mu.RUnlock()

	for _, jid := range jids {
		if jid.IsEmpty() {
			continue
		}
		if player := g.Players[NormalizeJID(jid)]; player != nil {
			return player
		}
	}
	return nil
}

func (g *GameState) GetPlayerByKey(key string) *models.Player {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.Players[key]
}

func (g *GameState) PlayerCount() int {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return len(g.Players)
}

func (g *GameState) HumanPlayerCount() int {
	g.mu.RLock()
	defer g.mu.RUnlock()

	count := 0
	for _, player := range g.Players {
		if !player.IsBot {
			count++
		}
	}
	return count
}

func (g *GameState) BotPlayerCount() int {
	g.mu.RLock()
	defer g.mu.RUnlock()

	count := 0
	for _, player := range g.Players {
		if player.IsBot {
			count++
		}
	}
	return count
}

func (g *GameState) JoinedPlayers() []*models.Player {
	g.mu.RLock()
	defer g.mu.RUnlock()

	players := make([]*models.Player, 0, len(g.joinOrder))
	for _, key := range g.joinOrder {
		players = append(players, g.Players[key])
	}
	return players
}

func (g *GameState) BotPlayers(aliveOnly bool) []*models.Player {
	g.mu.RLock()
	defer g.mu.RUnlock()

	players := make([]*models.Player, 0)
	for _, key := range g.joinOrder {
		player := g.Players[key]
		if !player.IsBot {
			continue
		}
		if aliveOnly && !player.Alive {
			continue
		}
		players = append(players, player)
	}
	return players
}

func (g *GameState) AlivePlayers() []*models.Player {
	g.mu.RLock()
	defer g.mu.RUnlock()

	alive := make([]*models.Player, 0, len(g.Players))
	for _, key := range g.joinOrder {
		player := g.Players[key]
		if player.Alive {
			alive = append(alive, player)
		}
	}
	return alive
}

func (g *GameState) AliveCount() int {
	g.mu.RLock()
	defer g.mu.RUnlock()

	total := 0
	for _, player := range g.Players {
		if player.Alive {
			total++
		}
	}
	return total
}

// EligibleVoters returns alive players who may cast a verdict vote (accused sits out).
func (g *GameState) EligibleVoters() []*models.Player {
	g.mu.RLock()
	defer g.mu.RUnlock()

	voters := make([]*models.Player, 0, len(g.joinOrder))
	for _, key := range g.joinOrder {
		if key == g.TrialTarget {
			continue
		}
		if p := g.Players[key]; p != nil && p.Alive {
			voters = append(voters, p)
		}
	}
	return voters
}

// EligibleNightTargets returns valid alive targets for an actor's night ability.
func (g *GameState) EligibleNightTargets(actor *models.Player) []*models.Player {
	g.mu.RLock()
	defer g.mu.RUnlock()

	if actor == nil || !actor.Alive {
		return nil
	}
	actorKey := NormalizeJID(actor.JID)

	targets := make([]*models.Player, 0, len(g.joinOrder))
	for _, key := range g.joinOrder {
		player := g.Players[key]
		if player == nil || !player.Alive {
			continue
		}
		switch actor.Role {
		case models.RoleMafia:
			if player.Role == models.RoleMafia {
				continue
			}
		case models.RolePolice:
			if key == actorKey {
				continue
			}
		case models.RoleDoctor:
			if key == actorKey && g.LastSelfSaved[actorKey] {
				continue
			}
		default:
			continue
		}
		targets = append(targets, player)
	}
	return targets
}

// ResolveTarget resolves a player by @mention, seat number ("1".."N"), phone suffix (>=4 digits), or name.
func (g *GameState) ResolveTarget(raw string, mentions []types.JID, aliveOnly bool) (*models.Player, error) {
	g.mu.RLock()
	defer g.mu.RUnlock()

	if len(mentions) > 0 {
		for _, mention := range mentions {
			if player := g.matchKeyLocked(NormalizeJID(mention), aliveOnly); player != nil {
				return player, nil
			}
		}
	}

	query := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(raw, "@"), "#"))
	if query == "" {
		return nil, errors.New("pick a target")
	}

	// Exact seat number takes precedence over phone digits.
	if seatNum, err := strconv.Atoi(query); err == nil && seatNum >= 1 && seatNum <= len(g.joinOrder) {
		player := g.Players[g.joinOrder[seatNum-1]]
		if player != nil {
			if aliveOnly && !player.Alive {
				return nil, fmt.Errorf("%s (Seat #%d) is already eliminated", player.Name, player.Seat)
			}
			return player, nil
		}
	}

	if digits := digitsOnly(query); len(digits) >= 4 {
		for _, key := range g.joinOrder {
			player := g.Players[key]
			if aliveOnly && !player.Alive {
				continue
			}
			if player.Phone == digits || strings.HasSuffix(player.Phone, digits) || strings.HasSuffix(player.JID.User, digits) {
				return player, nil
			}
		}
	}

	lowerQuery := strings.ToLower(query)
	var exactMatches []*models.Player
	var partialMatches []*models.Player
	for _, key := range g.joinOrder {
		player := g.Players[key]
		if aliveOnly && !player.Alive {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(player.Name))
		if name == lowerQuery {
			exactMatches = append(exactMatches, player)
		} else if strings.Contains(name, lowerQuery) {
			partialMatches = append(partialMatches, player)
		}
	}

	if len(exactMatches) == 1 {
		return exactMatches[0], nil
	}
	matches := partialMatches
	if len(exactMatches) > 1 {
		matches = exactMatches
	}

	switch len(matches) {
	case 0:
		return nil, fmt.Errorf("couldn't find %q in this game", query)
	case 1:
		return matches[0], nil
	default:
		return nil, fmt.Errorf("%q matches multiple players — try their seat number", query)
	}
}

func (g *GameState) AvailableTargetNames(actor *models.Player) []string {
	targets := g.EligibleNightTargets(actor)
	names := make([]string, 0, len(targets))
	for _, p := range targets {
		names = append(names, fmt.Sprintf("#%d %s", p.Seat, p.Name))
	}
	return names
}

func (g *GameState) matchKeyLocked(key string, aliveOnly bool) *models.Player {
	player := g.Players[key]
	if player == nil {
		return nil
	}
	if aliveOnly && !player.Alive {
		return nil
	}
	return player
}

func (g *GameState) ResetNightActions() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.resetNightActionsLocked()
}

func (g *GameState) ResetDayState() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.resetDayStateLocked()
}

func (g *GameState) resetNightActionsLocked() {
	g.MafiaVotes = make(map[string]string)
	g.DoctorSaves = make(map[string]string)
	g.PoliceChecks = make(map[string]string)
	for _, player := range g.Players {
		player.NightActionDone = false
	}
}

func (g *GameState) resetDayStateLocked() {
	g.Nominations = make(map[string]string)
	g.SkipVotes = make(map[string]bool)
	g.NominationWindowOpen = false
	g.TrialTarget = ""
	g.TrialVotes = make(map[string]bool)
}

func (g *GameState) NominationTallyList() []NominationTally {
	g.mu.RLock()
	defer g.mu.RUnlock()

	counts := make(map[string]int)
	for _, targetKey := range g.Nominations {
		counts[targetKey]++
	}

	list := make([]NominationTally, 0, len(counts))
	for targetKey, count := range counts {
		if p := g.Players[targetKey]; p != nil {
			list = append(list, NominationTally{Target: p, Count: count})
		}
	}
	slices.SortFunc(list, func(a, b NominationTally) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		return a.Target.Seat - b.Target.Seat
	})
	return list
}

func (g *GameState) AllAliveNominated() bool {
	g.mu.RLock()
	defer g.mu.RUnlock()

	alive := 0
	for _, key := range g.joinOrder {
		if p := g.Players[key]; p != nil && p.Alive {
			alive++
			if _, ok := g.Nominations[key]; !ok {
				return false
			}
		}
	}
	return alive > 0
}

func (g *GameState) SkipVoteStatus() (votes, needed int) {
	g.mu.RLock()
	defer g.mu.RUnlock()

	alive := 0
	for _, p := range g.Players {
		if p.Alive {
			alive++
		}
	}
	return len(g.SkipVotes), alive/2 + 1
}

func (g *GameState) TrialTally() (guilty, notGuilty, eligible, voted int) {
	g.mu.RLock()
	defer g.mu.RUnlock()

	for _, key := range g.joinOrder {
		if key == g.TrialTarget {
			continue
		}
		if p := g.Players[key]; p != nil && p.Alive {
			eligible++
			if v, ok := g.TrialVotes[key]; ok {
				voted++
				if v {
					guilty++
				} else {
					notGuilty++
				}
			}
		}
	}
	return guilty, notGuilty, eligible, voted
}

func (g *GameState) BeginNominationWindow() bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.NominationWindowOpen {
		return false
	}
	g.NominationWindowOpen = true
	return true
}

func (g *GameState) TeamNames(role models.Role) []string {
	g.mu.RLock()
	defer g.mu.RUnlock()

	names := make([]string, 0, len(g.Players))
	for _, key := range g.joinOrder {
		player := g.Players[key]
		if player.Role == role && player.Alive {
			names = append(names, player.Name)
		}
	}
	slices.Sort(names)
	return names
}

func (g *GameState) RemoveBotPlayers() int {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.Game.Phase != models.PhaseLobby {
		return 0
	}

	removed := 0
	nextOrder := make([]string, 0, len(g.joinOrder))
	for _, key := range g.joinOrder {
		player := g.Players[key]
		if player != nil && player.IsBot {
			delete(g.Players, key)
			removed++
			continue
		}
		nextOrder = append(nextOrder, key)
	}
	g.joinOrder = nextOrder
	g.renumberSeatsLocked()
	return removed
}

func fallbackName(name string, jid types.JID) string {
	name = strings.TrimSpace(name)
	if name != "" {
		return name
	}
	if jid.User != "" {
		return jid.User
	}
	return "Unknown"
}

func digitsOnly(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, value)
}
