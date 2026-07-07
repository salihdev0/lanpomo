package app

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
)

const (
	MaxMessages      = 100
	MaxMessageLength = 500
)

type Phase string

const (
	PhaseFocus Phase = "focus"
	PhaseBreak Phase = "break"
)

type SessionStatus string

const (
	StatusReady  SessionStatus = "ready"
	StatusActive SessionStatus = "active"
	StatusPaused SessionStatus = "paused"
)

type Peer struct {
	ID       string
	Name     string
	Host     bool
	JoinedAt time.Time
	LastSeen time.Time
}

type Message struct {
	ID        string
	PeerID    string
	PeerName  string
	Text      string
	CreatedAt time.Time
}

type Completion struct {
	ID          int64     `json:"id"`
	SessionID   string    `json:"sessionId"`
	Name        string    `json:"name"`
	Message     string    `json:"message"`
	CompletedAt time.Time `json:"completedAt"`
}

type Session struct {
	ID                            string
	Name                          string
	HostPeerID                    string
	AllowEveryoneControl          bool
	Focus                         time.Duration
	Break                         time.Duration
	Rounds                        int
	CurrentRound                  int
	Phase                         Phase
	Status                        SessionStatus
	PhaseEndsAt                   time.Time
	Remaining                     time.Duration
	Peers                         map[string]Peer
	Messages                      []Message
	CompletedCount                int64
	NativeNotifiedCompletionCount int64
	LastCompletionAt              time.Time
	CreatedAt                     time.Time
	UpdatedAt                     time.Time
}

type Store struct {
	mu       sync.RWMutex
	sessions map[string]*Session
	events   map[string][]chan struct{}
	now      func() time.Time
}

func NewStore() *Store {
	return &Store{
		sessions: map[string]*Session{},
		events:   map[string][]chan struct{}{},
		now:      time.Now,
	}
}

type CreateSessionInput struct {
	Name      string
	PeerID    string
	PeerName  string
	FocusMins int
	BreakMins int
	Rounds    int
}

func (s *Store) Create(input CreateSessionInput) Session {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	id := RandomID(4)
	if input.Name == "" {
		input.Name = "Focus room"
	}
	if input.FocusMins <= 0 {
		input.FocusMins = 25
	}
	if input.BreakMins <= 0 {
		input.BreakMins = 5
	}
	if input.Rounds <= 0 {
		input.Rounds = 4
	}
	session := &Session{
		ID:           id,
		Name:         input.Name,
		HostPeerID:   input.PeerID,
		Focus:        time.Duration(input.FocusMins) * time.Minute,
		Break:        time.Duration(input.BreakMins) * time.Minute,
		Rounds:       input.Rounds,
		CurrentRound: 1,
		Phase:        PhaseFocus,
		Status:       StatusReady,
		Remaining:    time.Duration(input.FocusMins) * time.Minute,
		Peers:        map[string]Peer{},
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	session.Peers[input.PeerID] = Peer{ID: input.PeerID, Name: input.PeerName, Host: true, JoinedAt: now, LastSeen: now}
	s.sessions[id] = session
	return session.snapshot(s.now())
}

func (s *Store) List() []Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Session, 0, len(s.sessions))
	for _, session := range s.sessions {
		out = append(out, session.snapshot(s.now()))
	}
	return out
}

func (s *Store) Get(id string) (Session, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	session, ok := s.sessions[id]
	if !ok {
		return Session{}, false
	}
	return session.snapshot(s.now()), true
}

func (s *Store) Join(id, peerID, peerName string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[id]
	if !ok {
		return Session{}, errors.New("session not found")
	}
	now := s.now()
	existing := session.Peers[peerID]
	session.Peers[peerID] = Peer{ID: peerID, Name: peerName, Host: existing.Host || peerID == session.HostPeerID, JoinedAt: chooseTime(existing.JoinedAt, now), LastSeen: now}
	session.UpdatedAt = now
	s.notifyLocked(id)
	return session.snapshot(s.now()), nil
}

func (s *Store) Command(id, peerID, command string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[id]
	if !ok {
		return Session{}, errors.New("session not found")
	}
	if !session.canControl(peerID) {
		return Session{}, errors.New("only the host can control the timer")
	}
	now := s.now()
	session.applyElapsed(now)
	switch command {
	case "start", "resume":
		if session.Status != StatusActive {
			session.Status = StatusActive
			session.PhaseEndsAt = now.Add(session.Remaining)
		}
	case "pause":
		if session.Status == StatusActive {
			session.Status = StatusPaused
			session.PhaseEndsAt = time.Time{}
		}
	case "skip":
		session.advancePhase(now)
	case "reset":
		session.CurrentRound = 1
		session.Phase = PhaseFocus
		session.Status = StatusReady
		session.Remaining = session.Focus
		session.PhaseEndsAt = time.Time{}
	default:
		return Session{}, errors.New("unknown command")
	}
	session.UpdatedAt = now
	s.notifyLocked(id)
	return session.snapshot(s.now()), nil
}

func (s *Store) Tick(id string) (Session, *Completion, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[id]
	if !ok {
		return Session{}, nil, false
	}
	_ = session.applyElapsed(s.now())
	completion := session.nextNativeCompletionLocked()
	return session.snapshot(s.now()), completion, true
}

func (s *Store) SetSharedControl(id, peerID string, enabled bool) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[id]
	if !ok {
		return Session{}, errors.New("session not found")
	}
	if session.HostPeerID != peerID {
		return Session{}, errors.New("only the host can change permissions")
	}
	session.AllowEveryoneControl = enabled
	session.UpdatedAt = s.now()
	s.notifyLocked(id)
	return session.snapshot(s.now()), nil
}

func (s *Store) AddMessage(id, peerID, peerName, text string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[id]
	if !ok {
		return Session{}, errors.New("session not found")
	}
	if _, ok := session.Peers[peerID]; !ok {
		return Session{}, errors.New("peer is not joined")
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return session.snapshot(s.now()), errors.New("message is empty")
	}
	if len([]rune(text)) > MaxMessageLength {
		text = string([]rune(text)[:MaxMessageLength])
	}
	now := s.now()
	session.Messages = append(session.Messages, Message{
		ID:        RandomID(8),
		PeerID:    peerID,
		PeerName:  peerName,
		Text:      text,
		CreatedAt: now,
	})
	if len(session.Messages) > MaxMessages {
		session.Messages = session.Messages[len(session.Messages)-MaxMessages:]
	}
	session.UpdatedAt = now
	s.notifyLocked(id)
	return session.snapshot(s.now()), nil
}

func (s *Store) Subscribe(id string) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	s.events[id] = append(s.events[id], ch)
	s.mu.Unlock()
	cancel := func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		subs := s.events[id]
		for i, sub := range subs {
			if sub == ch {
				s.events[id] = append(subs[:i], subs[i+1:]...)
				break
			}
		}
		close(ch)
	}
	return ch, cancel
}

func (s *Store) notifyLocked(id string) {
	for _, ch := range s.events[id] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (s *Session) snapshot(now time.Time) Session {
	cp := *s
	cp.Peers = make(map[string]Peer, len(s.Peers))
	for id, peer := range s.Peers {
		cp.Peers[id] = peer
	}
	cp.Messages = append([]Message(nil), s.Messages...)
	_ = cp.applyElapsed(now)
	return cp
}

func (s *Session) CanControl(peerID string) bool {
	return s.canControl(peerID)
}

func (s *Session) canControl(peerID string) bool {
	return s.HostPeerID == peerID || s.AllowEveryoneControl
}

func (s *Session) Completion() *Completion {
	if s.CompletedCount == 0 {
		return nil
	}
	return &Completion{
		ID:          s.CompletedCount,
		SessionID:   s.ID,
		Name:        s.Name,
		Message:     s.Name + " is complete.",
		CompletedAt: s.LastCompletionAt,
	}
}

func (s *Session) nextNativeCompletionLocked() *Completion {
	if s.CompletedCount <= s.NativeNotifiedCompletionCount {
		return nil
	}
	s.NativeNotifiedCompletionCount = s.CompletedCount
	return s.Completion()
}

func (s *Session) applyElapsed(now time.Time) *Completion {
	if s.Status != StatusActive || s.PhaseEndsAt.IsZero() {
		return nil
	}
	var completion *Completion
	for !now.Before(s.PhaseEndsAt) {
		if done := s.advancePhase(s.PhaseEndsAt); done != nil {
			completion = done
		}
		if s.Status != StatusActive {
			return completion
		}
	}
	s.Remaining = s.PhaseEndsAt.Sub(now).Round(time.Second)
	if s.Remaining < 0 {
		s.Remaining = 0
	}
	return completion
}

func (s *Session) advancePhase(now time.Time) *Completion {
	if s.Phase == PhaseFocus {
		s.Phase = PhaseBreak
		s.Remaining = s.Break
	} else {
		if s.CurrentRound >= s.Rounds {
			s.Status = StatusReady
			s.CurrentRound = 1
			s.Phase = PhaseFocus
			s.Remaining = s.Focus
			s.PhaseEndsAt = time.Time{}
			s.CompletedCount++
			s.LastCompletionAt = now
			return &Completion{
				ID:          s.CompletedCount,
				SessionID:   s.ID,
				Name:        s.Name,
				Message:     s.Name + " is complete.",
				CompletedAt: now,
			}
		}
		s.CurrentRound++
		s.Phase = PhaseFocus
		s.Remaining = s.Focus
	}
	if s.Status == StatusActive {
		s.PhaseEndsAt = now.Add(s.Remaining)
	} else {
		s.PhaseEndsAt = time.Time{}
	}
	return nil
}

func chooseTime(value, fallback time.Time) time.Time {
	if value.IsZero() {
		return fallback
	}
	return value
}

func RandomID(bytes int) string {
	buf := make([]byte, bytes)
	if _, err := rand.Read(buf); err != nil {
		return hex.EncodeToString([]byte(time.Now().Format("150405.000000")))
	}
	return hex.EncodeToString(buf)
}
