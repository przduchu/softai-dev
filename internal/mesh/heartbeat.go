// Package mesh — obecność agenta w szynie Redis roju (presence heartbeat). Czysty move z main.go (#5).
package mesh

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

var (
	hbMu     sync.Mutex
	hbCancel context.CancelFunc
)

// StartHeartbeat melduje obecność agenta kluczem agent:heartbeat:<name> (TTL 30s, odświeżanie 5s).
// rdb=nil → no-op. StopHeartbeat() anuluje pętlę przy wyjściu z CLI.
func StartHeartbeat(rdb *redis.Client, name string) {
	if rdb == nil {
		return
	}
	hbMu.Lock()
	if hbCancel != nil {
		hbCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	hbCancel = cancel
	hbMu.Unlock()

	go func() {
		failStreak := 0
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}
			opCtx, opCancel := context.WithTimeout(ctx, 3*time.Second)
			err := rdb.Set(opCtx, "agent:heartbeat:"+name, time.Now().Format(time.RFC3339), 30*time.Second).Err()
			opCancel()
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				failStreak++
				backoff := time.Duration(failStreak) * 5 * time.Second
				if backoff > 60*time.Second {
					backoff = 60 * time.Second
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(backoff):
				}
				continue
			}
			failStreak = 0
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
	}()
}

// StopHeartbeat — anuluje pętlę presence (wywołaj przed Close Redisa / os.Exit).
func StopHeartbeat() {
	hbMu.Lock()
	defer hbMu.Unlock()
	if hbCancel != nil {
		hbCancel()
		hbCancel = nil
	}
}
