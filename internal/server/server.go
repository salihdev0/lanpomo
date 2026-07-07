package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/salihdev0/lanpomo/internal/app"
	"github.com/salihdev0/lanpomo/internal/ui"
	"github.com/salihdev0/lanpomo/internal/ui/templates"
)

type Server struct {
	HTTP      *http.Server
	cfg       app.Config
	log       *slog.Logger
	store     *app.Store
	discovery *app.Discovery
	notifier  Notifier
}

type Notifier interface {
	Notify(title, message string)
}

type noopNotifier struct{}

func (noopNotifier) Notify(_, _ string) {}

type darwinNotifier struct{}

func (darwinNotifier) Notify(title, message string) {
	script := fmt.Sprintf("display notification %q with title %q", message, title)
	_ = exec.Command("osascript", "-e", script).Start()
}

func New(cfg app.Config, log *slog.Logger) *Server {
	store := app.NewStore()
	discovery := app.NewDiscovery(cfg, log)
	s := &Server{cfg: cfg, log: log, store: store, discovery: discovery, notifier: defaultNotifier()}
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.home)
	mux.HandleFunc("/profile", s.profile)
	mux.HandleFunc("/sessions", s.sessions)
	mux.HandleFunc("/sessions/", s.sessionRoutes)
	mux.HandleFunc("/discover", s.discover)
	mux.HandleFunc("/api/status", s.status)
	mux.Handle("/static/", http.StripPrefix("/static/", staticHandler(cfg)))
	s.HTTP = &http.Server{Addr: cfg.Addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	return s
}

func defaultNotifier() Notifier {
	if runtime.GOOS == "darwin" {
		return darwinNotifier{}
	}
	return noopNotifier{}
}

func (s *Server) ListenAndServe() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.discovery.Register(ctx)
	return s.HTTP.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.HTTP.Shutdown(ctx)
}

func (s *Server) LANURL() string {
	return "http://" + net.JoinHostPort(s.cfg.LANHost, strconv.Itoa(app.PortFromAddr(s.cfg.Addr)))
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	peerID, peerName := s.peer(w, r)
	render(w, r, templates.Home(templates.PageData{
		Asset:    s.asset,
		PeerID:   peerID,
		PeerName: peerName,
		LANURL:   s.LANURL(),
		Sessions: s.store.List(),
	}))
}

func (s *Server) profile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	_, _ = s.peer(w, r)
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		name = s.deviceName(r)
	}
	http.SetCookie(w, &http.Cookie{Name: "lanpomo_name", Value: name, Path: "/", SameSite: http.SameSiteLaxMode, MaxAge: 60 * 60 * 24 * 365})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) sessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	peerID, peerName := s.peer(w, r)
	session := s.store.Create(app.CreateSessionInput{
		Name:      strings.TrimSpace(r.FormValue("name")),
		PeerID:    peerID,
		PeerName:  peerName,
		FocusMins: atoi(r.FormValue("focus"), 25),
		BreakMins: atoi(r.FormValue("break"), 5),
		Rounds:    atoi(r.FormValue("rounds"), 4),
	})
	http.Redirect(w, r, "/sessions/"+session.ID, http.StatusSeeOther)
}

func (s *Server) sessionRoutes(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/sessions/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	id := parts[0]
	if len(parts) == 1 && r.Method == http.MethodGet {
		s.sessionPage(w, r, id)
		return
	}
	if len(parts) != 2 {
		http.NotFound(w, r)
		return
	}
	switch parts[1] {
	case "events":
		s.events(w, r, id)
	case "join":
		s.join(w, r, id)
	case "permissions":
		s.permissions(w, r, id)
	case "messages":
		s.message(w, r, id)
	case "start", "pause", "resume", "skip", "reset":
		s.command(w, r, id, parts[1])
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) sessionPage(w http.ResponseWriter, r *http.Request, id string) {
	peerID, peerName := s.peer(w, r)
	session, err := s.store.Join(id, peerID, peerName)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	render(w, r, templates.SessionPage(templates.PageData{
		Asset:    s.asset,
		PeerID:   peerID,
		PeerName: peerName,
		LANURL:   s.LANURL(),
		Session:  session,
	}))
}

func (s *Server) join(w http.ResponseWriter, r *http.Request, id string) {
	peerID, peerName := s.peer(w, r)
	session, err := s.store.Join(id, peerID, peerName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	render(w, r, templates.SessionState(session, peerID))
}

func (s *Server) command(w http.ResponseWriter, r *http.Request, id, command string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	peerID, _ := s.peer(w, r)
	session, err := s.store.Command(id, peerID, command)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	render(w, r, templates.SessionState(session, peerID))
}

func (s *Server) permissions(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	peerID, _ := s.peer(w, r)
	enabled := r.FormValue("shared_control") == "on"
	session, err := s.store.SetSharedControl(id, peerID, enabled)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	render(w, r, templates.SessionState(session, peerID))
}

func (s *Server) message(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	peerID, peerName := s.peer(w, r)
	session, err := s.store.AddMessage(id, peerID, peerName, r.FormValue("message"))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
	}
	render(w, r, templates.SessionState(session, peerID))
}

func (s *Server) events(w http.ResponseWriter, r *http.Request, id string) {
	peerID, _ := s.peer(w, r)
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch, cancel := s.store.Subscribe(id)
	defer cancel()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	writeComponent := func(event string, component interface {
		Render(context.Context, io.Writer) error
	}) bool {
		var buf bytes.Buffer
		if err := component.Render(r.Context(), &buf); err != nil {
			return false
		}
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, strings.ReplaceAll(buf.String(), "\n", ""))
		flusher.Flush()
		return true
	}
	writeJSON := func(event string, payload any) bool {
		data, err := json.Marshal(payload)
		if err != nil {
			return false
		}
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
		flusher.Flush()
		return true
	}
	writeState := func() bool {
		session, ok := s.store.Get(id)
		if !ok {
			return false
		}
		return writeComponent("state", templates.SessionState(session, peerID))
	}
	var lastCompletionID int64
	writeTick := func() bool {
		session, nativeCompletion, ok := s.store.Tick(id)
		if !ok {
			return false
		}
		if !writeComponent("tick", templates.TimerPanelInner(session, peerID)) {
			return false
		}
		if nativeCompletion != nil {
			s.notifier.Notify("Lanpomo", nativeCompletion.Message)
		}
		if session.CompletedCount > lastCompletionID {
			lastCompletionID = session.CompletedCount
			if completion := session.Completion(); completion != nil {
				return writeJSON("complete", completion)
			}
		}
		return true
	}
	if !writeState() {
		return
	}
	initial, ok := s.store.Get(id)
	if !ok {
		return
	}
	lastCompletionID = initial.CompletedCount
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			if !writeState() {
				return
			}
		case <-ticker.C:
			if !writeTick() {
				return
			}
		}
	}
}

func (s *Server) discover(w http.ResponseWriter, r *http.Request) {
	render(w, r, templates.DiscoveryList(s.discovery.Browse(r.Context())))
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.Status())
}

func (s *Server) peer(w http.ResponseWriter, r *http.Request) (string, string) {
	idCookie, err := r.Cookie("lanpomo_peer")
	id := ""
	if err == nil {
		id = idCookie.Value
	}
	if id == "" {
		id = app.RandomID(8)
		http.SetCookie(w, &http.Cookie{Name: "lanpomo_peer", Value: id, Path: "/", SameSite: http.SameSiteLaxMode, MaxAge: 60 * 60 * 24 * 365})
	}
	name := "Guest"
	if nameCookie, err := r.Cookie("lanpomo_name"); err == nil && nameCookie.Value != "" {
		name = nameCookie.Value
	} else {
		name = s.deviceName(r)
		http.SetCookie(w, &http.Cookie{Name: "lanpomo_name", Value: name, Path: "/", SameSite: http.SameSiteLaxMode, MaxAge: 60 * 60 * 24 * 365})
	}
	return id, name
}

func (s *Server) deviceName(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if host == "" || host == "::1" || host == "127.0.0.1" || host == s.cfg.LANHost {
		if name, err := os.Hostname(); err == nil {
			if cleaned := cleanDeviceName(name); cleaned != "" {
				return cleaned
			}
		}
	}
	if names, err := net.LookupAddr(host); err == nil {
		for _, name := range names {
			if cleaned := cleanDeviceName(name); cleaned != "" {
				return cleaned
			}
		}
	}
	if parsed := net.ParseIP(host); parsed != nil {
		if parsed = parsed.To4(); parsed != nil {
			return "Device " + strconv.Itoa(int(parsed[3]))
		}
	}
	return "Device"
}

func cleanDeviceName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimSuffix(name, ".")
	name = strings.TrimSuffix(name, ".local")
	if name == "" || name == "localhost" {
		return ""
	}
	return name
}

func (s *Server) asset(path string) string {
	if s.cfg.Dev {
		return "http://127.0.0.1:5173/" + strings.TrimPrefix(path, "/")
	}
	if path == "web/app.js" {
		return "/static/assets/app.js"
	}
	if path == "web/style.css" {
		return "/static/assets/app.css"
	}
	return "/static/" + path
}

func staticHandler(cfg app.Config) http.Handler {
	sub, err := fs.Sub(ui.Static, "static")
	if err != nil {
		return http.NotFoundHandler()
	}
	return http.FileServer(http.FS(sub))
}

func render(w http.ResponseWriter, r *http.Request, component interface {
	Render(context.Context, io.Writer) error
}) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := component.Render(r.Context(), w); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func atoi(value string, fallback int) int {
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}
