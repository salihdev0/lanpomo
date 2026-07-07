package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/getlantern/systray"
	"github.com/salihdev0/lanpomo/internal/app"
	"github.com/salihdev0/lanpomo/internal/server"
)

const localURL = "http://127.0.0.1:8080"
const maxMenuSessions = 5

var (
	appServer     *server.Server
	startedServer bool
)

type menuState struct {
	cfg          app.Config
	lanURL       string
	statusItem   *systray.MenuItem
	lanItem      *systray.MenuItem
	countItem    *systray.MenuItem
	sessionItems []*systray.MenuItem
	openItems    []*systray.MenuItem
	openItem     *systray.MenuItem
	copyLocal    *systray.MenuItem
	copyLAN      *systray.MenuItem
	quitItem     *systray.MenuItem
	status       server.Status
}

func main() {
	if runtime.GOOS != "darwin" {
		fmt.Println("lanpomo-macos is a macOS menubar app")
		return
	}

	log.SetOutput(ioDiscard{})
	systray.Run(onReady, onExit)
}

func onReady() {
	go waitForSignal()
	systray.SetTitle("LP")
	systray.SetTooltip("Lanpomo")
	cfg := app.LoadConfig()
	state := &menuState{
		cfg:    cfg,
		lanURL: "http://" + net.JoinHostPort(cfg.LANHost, fmt.Sprint(app.PortFromAddr(cfg.Addr))),
	}
	state.statusItem = systray.AddMenuItem("Lanpomo: Starting", "Server status")
	state.statusItem.Disable()
	state.lanItem = systray.AddMenuItem("LAN: ...", "LAN URL")
	state.lanItem.Disable()
	state.countItem = systray.AddMenuItem("Sessions: 0", "Session count")
	state.countItem.Disable()
	systray.AddSeparator()
	for i := 0; i < maxMenuSessions; i++ {
		sessionItem := systray.AddMenuItem("No active sessions", "Session status")
		sessionItem.Disable()
		openSession := systray.AddMenuItem("Open Session", "Open this session")
		sessionItem.Hide()
		openSession.Hide()
		state.sessionItems = append(state.sessionItems, sessionItem)
		state.openItems = append(state.openItems, openSession)
	}
	systray.AddSeparator()
	state.openItem = systray.AddMenuItem("Open Lanpomo", "Open Lanpomo in the browser")
	state.copyLocal = systray.AddMenuItem("Copy Local URL", "Copy local Lanpomo URL")
	state.copyLAN = systray.AddMenuItem("Copy LAN URL", "Copy LAN URL for other devices")
	systray.AddSeparator()
	state.quitItem = systray.AddMenuItem("Quit", "Stop Lanpomo")

	if !serverAvailable("127.0.0.1:8080") {
		startServer(cfg)
	}
	_ = exec.Command("open", localURL).Start()
	refreshMenu(state)

	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				refreshMenu(state)
			case <-state.openItem.ClickedCh:
				_ = exec.Command("open", localURL).Start()
			case <-state.copyLocal.ClickedCh:
				copyToPasteboard(localURL)
			case <-state.copyLAN.ClickedCh:
				copyToPasteboard(state.lanURL)
			case <-state.quitItem.ClickedCh:
				systray.Quit()
				return
			default:
				for i, item := range state.openItems {
					select {
					case <-item.ClickedCh:
						openSession(state, i)
					default:
					}
				}
				time.Sleep(100 * time.Millisecond)
			}
		}
	}()
}

func refreshMenu(state *menuState) {
	status, err := currentStatus()
	if err != nil {
		state.status = server.Status{Running: false, LocalURL: localURL, LANURL: state.lanURL}
		state.statusItem.SetTitle("Lanpomo: Unreachable")
		state.lanItem.SetTitle("LAN: " + state.lanURL)
		state.countItem.SetTitle("Sessions: unknown")
		hideSessionItems(state)
		systray.SetTooltip("Lanpomo unreachable")
		return
	}
	state.status = status
	state.statusItem.SetTitle("Lanpomo: Running")
	state.lanItem.SetTitle("LAN: " + status.LANURL)
	state.countItem.SetTitle(fmt.Sprintf("Sessions: %d", status.SessionCount))
	systray.SetTooltip(fmt.Sprintf("Lanpomo - %d session(s)", status.SessionCount))
	for i := range state.sessionItems {
		if i >= len(status.Sessions) {
			state.sessionItems[i].Hide()
			state.openItems[i].Hide()
			continue
		}
		session := status.Sessions[i]
		state.sessionItems[i].SetTitle(sessionMenuTitle(session))
		state.sessionItems[i].Show()
		state.openItems[i].SetTitle("Open " + session.Name)
		state.openItems[i].Show()
	}
}

func hideSessionItems(state *menuState) {
	for i := range state.sessionItems {
		state.sessionItems[i].Hide()
		state.openItems[i].Hide()
	}
}

func currentStatus() (server.Status, error) {
	if startedServer && appServer != nil {
		return appServer.Status(), nil
	}
	client := http.Client{Timeout: 800 * time.Millisecond}
	resp, err := client.Get(localURL + "/api/status")
	if err != nil {
		return server.Status{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return server.Status{}, fmt.Errorf("status endpoint returned %d", resp.StatusCode)
	}
	var status server.Status
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		return server.Status{}, err
	}
	return status, nil
}

func sessionMenuTitle(session server.SessionSummary) string {
	return fmt.Sprintf("%s - %s %s - Round %d/%d - %d people", session.Name, session.Phase, session.Remaining, session.CurrentRound, session.Rounds, session.ParticipantCount)
}

func openSession(state *menuState, index int) {
	if index >= len(state.status.Sessions) {
		return
	}
	_ = exec.Command("open", localURL+state.status.Sessions[index].URL).Start()
}

func startServer(cfg app.Config) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	srv := server.New(cfg, logger)
	appServer = srv
	startedServer = true

	go func() {
		logger.Info("lanpomo menubar listening", "local", localURL, "lan", srv.LANURL())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "err", err)
			os.Exit(1)
		}
	}()

	waitForServer("127.0.0.1:8080", 2*time.Second)
}

func onExit() {
	if !startedServer || appServer == nil {
		return
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = appServer.Shutdown(shutdownCtx)
}

func copyToPasteboard(value string) {
	cmd := exec.Command("pbcopy")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return
	}
	if err := cmd.Start(); err != nil {
		return
	}
	_, _ = stdin.Write([]byte(value))
	_ = stdin.Close()
	_ = cmd.Wait()
}

func waitForSignal() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	systray.Quit()
}

type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) {
	return len(p), nil
}

func serverAvailable(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func waitForServer(addr string, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if serverAvailable(addr) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}
