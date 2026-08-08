// Package mesh — połączenie z Redisem roju: primary (LAN) → fallback (Tailscale), bez blokady CLI.
package mesh

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	dialTimeout  = 2 * time.Second
	readTimeout  = 3 * time.Second
	writeTimeout = 3 * time.Second
	pingTimeout  = 2 * time.Second
)

// Conn — wynik Connect: klient (może być nil przy OFFLINE), adres użyty oraz etykieta do bannera.
type Conn struct {
	Client *redis.Client
	Addr   string
	Label  string // np. "ONLINE (192.168.1.25:6379)" / "ONLINE (100.93…:6379, tailscale)" / "OFFLINE"
}

func newClient(addr string) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:         addr,
		DialTimeout:  dialTimeout,
		ReadTimeout:  readTimeout,
		WriteTimeout: writeTimeout,
		MaxRetries:   0, // Ping przy starcie: fail-fast (bez retry-storm przy OFFLINE)
		PoolSize:     4,
	})
}

func pingOK(rdb *redis.Client) bool {
	ctx, cancel := context.WithTimeout(context.Background(), pingTimeout)
	defer cancel()
	return rdb.Ping(ctx).Err() == nil
}

// Connect próbuje primary, potem fallback. Przy obu failach zwraca Client=nil i Label=OFFLINE —
// CLI startuje dalej (heartbeat/listen no-op).
func Connect(primary, fallback string) Conn {
	if primary == "" {
		primary = "localhost:6379"
	}
	candidates := []struct {
		addr string
		via  string
	}{{primary, ""}}
	if fallback != "" && fallback != primary {
		candidates = append(candidates, struct {
			addr string
			via  string
		}{fallback, "tailscale"})
	}

	for _, c := range candidates {
		rdb := newClient(c.addr)
		if pingOK(rdb) {
			label := fmt.Sprintf("ONLINE (%s)", c.addr)
			if c.via != "" {
				label = fmt.Sprintf("ONLINE (%s, %s)", c.addr, c.via)
			}
			return Conn{Client: rdb, Addr: c.addr, Label: label}
		}
		_ = rdb.Close()
	}
	return Conn{Label: "OFFLINE"}
}
