// Package mesh — obecność agenta w szynie Redis roju (presence heartbeat). Czysty move z main.go (#5).
package mesh

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// StartHeartbeat melduje obecność agenta kluczem agent:heartbeat:<name> (TTL 30s, odświeżanie 5s).
// Uruchamiane jako goroutine; brak Redisa nie blokuje CLI (błędy Set ignorowane jak w V2).
func StartHeartbeat(rdb *redis.Client, name string) {
	ctx := context.Background()
	go func() {
		for {
			rdb.Set(ctx, "agent:heartbeat:"+name, time.Now().Format(time.RFC3339), 30*time.Second)
			time.Sleep(5 * time.Second)
		}
	}()
}
