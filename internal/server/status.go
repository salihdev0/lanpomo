package server

import (
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/salihdev0/lanpomo/internal/app"
)

type Status struct {
	Running      bool             `json:"running"`
	LocalURL     string           `json:"localUrl"`
	LANURL       string           `json:"lanUrl"`
	SessionCount int              `json:"sessionCount"`
	Sessions     []SessionSummary `json:"sessions"`
}

type SessionSummary struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	URL              string `json:"url"`
	Status           string `json:"status"`
	Phase            string `json:"phase"`
	Remaining        string `json:"remaining"`
	CurrentRound     int    `json:"currentRound"`
	Rounds           int    `json:"rounds"`
	ParticipantCount int    `json:"participantCount"`
}

func (s *Server) Status() Status {
	sessions := s.store.List()
	summaries := make([]SessionSummary, 0, len(sessions))
	for _, session := range sessions {
		summaries = append(summaries, sessionSummary(session))
	}
	return Status{
		Running:      true,
		LocalURL:     localURLForAddr(s.cfg.Addr),
		LANURL:       s.LANURL(),
		SessionCount: len(summaries),
		Sessions:     summaries,
	}
}

func sessionSummary(session app.Session) SessionSummary {
	return SessionSummary{
		ID:               session.ID,
		Name:             session.Name,
		URL:              "/sessions/" + session.ID,
		Status:           string(session.Status),
		Phase:            string(session.Phase),
		Remaining:        formatRemaining(session.Remaining),
		CurrentRound:     session.CurrentRound,
		Rounds:           session.Rounds,
		ParticipantCount: len(session.Peers),
	}
}

func localURLForAddr(addr string) string {
	port := app.PortFromAddr(addr)
	if port == 0 {
		port = 8080
	}
	return "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
}

func formatRemaining(value time.Duration) string {
	if value < 0 {
		value = 0
	}
	total := int(value.Round(time.Second).Seconds())
	return fmt.Sprintf("%02d:%02d", total/60, total%60)
}
