package app

import (
	"context"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/grandcat/zeroconf"
)

const mdnsService = "_lanpomo._tcp"

type DiscoveredSession struct {
	Name string
	Host string
	Port int
	URL  string
}

type Discovery struct {
	cfg    Config
	log    *slog.Logger
	server *zeroconf.Server
}

func NewDiscovery(cfg Config, log *slog.Logger) *Discovery {
	return &Discovery{cfg: cfg, log: log}
}

func (d *Discovery) Register(ctx context.Context) {
	port := PortFromAddr(d.cfg.Addr)
	if port == 0 {
		return
	}
	server, err := zeroconf.Register("Lanpomo", mdnsService, "local.", port, []string{"path=/"}, nil)
	if err != nil {
		d.log.Warn("mdns registration failed", "err", err)
		return
	}
	d.server = server
	go func() {
		<-ctx.Done()
		server.Shutdown()
	}()
}

func (d *Discovery) Browse(ctx context.Context) []DiscoveredSession {
	resolver, err := zeroconf.NewResolver(nil)
	if err != nil {
		return nil
	}
	entries := make(chan *zeroconf.ServiceEntry)
	out := []DiscoveredSession{}
	browseCtx, cancel := context.WithTimeout(ctx, 700*time.Millisecond)
	defer cancel()
	go func() {
		for entry := range entries {
			host := firstEntryIPv4(entry)
			if host == "" {
				host = strings.TrimSuffix(entry.HostName, ".")
			}
			out = append(out, DiscoveredSession{
				Name: entry.Instance,
				Host: host,
				Port: entry.Port,
				URL:  "http://" + net.JoinHostPort(host, strconv.Itoa(entry.Port)),
			})
		}
	}()
	_ = resolver.Browse(browseCtx, mdnsService, "local.", entries)
	<-browseCtx.Done()
	return out
}

func firstEntryIPv4(entry *zeroconf.ServiceEntry) string {
	for _, ip := range entry.AddrIPv4 {
		return ip.String()
	}
	return ""
}

func PortFromAddr(addr string) int {
	_, portValue, err := net.SplitHostPort(addr)
	if err != nil {
		if strings.HasPrefix(addr, ":") {
			portValue = strings.TrimPrefix(addr, ":")
		}
	}
	port, _ := strconv.Atoi(portValue)
	return port
}
