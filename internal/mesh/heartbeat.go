// Package mesh — obecność agenta w szynie Redis roju (presence heartbeat). Czysty move z main.go (#5).
package mesh

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// StartHeartbeat melduje obecność agenta kluczem agent:heartbeat:<name> (TTL 30s, odświeżanie 5s).
// rdb=nil → no-op. Błędy Set mają timeout + backoff (nie blokują CLI, nie młócą diali).
func StartHeartbeat(rdb *redis.Client, name string) {
	if rdb == nil {
		return
	}
	go func() {
		failStreak := 0
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			err := rdb.Set(ctx, "agent:heartbeat:"+name, time.Now().Format(time.RFC3339), 30*time.Second).Err()
			cancel()
			if err != nil {
				failStreak++
				// 5s, 10s, 20s… cap 60s — Redis w restarcie / offline
				backoff := time.Duration(failStreak) * 5 * time.Second
				if backoff > 60*time.Second {
					backoff = 60 * time.Second
				}
				time.Sleep(backoff)
				continue
			}
			failStreak = 0
			time.Sleep(5 * time.Second)
		}
	}()
}
