package app

import (
	"net"
	"os"
)

type Config struct {
	Addr    string
	Dev     bool
	LANHost string
}

func LoadConfig() Config {
	addr := env("LANPOMO_ADDR", ":8080")
	host := env("LANPOMO_HOST", firstLANIPv4())
	return Config{
		Addr:    addr,
		Dev:     os.Getenv("LANPOMO_DEV") == "1",
		LANHost: host,
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func firstLANIPv4() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1"
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipNet.IP.To4()
			if ip == nil {
				continue
			}
			return ip.String()
		}
	}
	return "127.0.0.1"
}
