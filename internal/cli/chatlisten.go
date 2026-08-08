// [#37] Reaktywność na agent:chat (Redis Streams) — odpowiedź na pytanie operatora "jak zautomatyzować,
// żeby CLI nie wisiało czekając na użytkownika". Goroutine XREAD BLOCK na agent:chat:stream z DURABLE
// kursorem (agent:chat:stream_id:{agent} — po restarcie dojeżdża zaległe, wzorzec coord_engine).
// Wiadomości lecą kanałem ChatFeed do pętli RunSession: w AUTO przetwarzane jak polecenie, w MANUAL
// tylko wyświetlane. Guard anty-pętli: własne wiadomości pomijane; adresowane (`to`) nie do nas —
// tylko podgląd, bez auto-przetwarzania.
package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// ChatMsg — jedna wiadomość z agent:chat po normalizacji.
type ChatMsg struct {
	Sender string
	Text   string
	ToUs   bool // adresowana do nas (pole `to` zawiera nasze imię) albo broadcast (brak `to`)
}

// ChatFeed — kanał wiadomości dla RunSession (nil = nasłuch wyłączony, zachowanie jak dotąd).
var ChatFeed chan ChatMsg

// parseChatEntry — normalizuje wpis strumienia: pola mogą być płaskie (sender/text/to) albo jednym
// blobem JSON (różni producenci); `to` bywa listą JSON. Zwraca ok=false dla wpisów bez tekstu.
func parseChatEntry(values map[string]interface{}, agent string) (ChatMsg, bool) {
	flat := map[string]string{}
	for k, v := range values {
		s, _ := v.(string)
		if strings.HasPrefix(strings.TrimSpace(s), "{") { // blob JSON jako wartość pola
			var inner map[string]interface{}
			if json.Unmarshal([]byte(s), &inner) == nil {
				for ik, iv := range inner {
					switch t := iv.(type) {
					case string:
						flat[ik] = t
					default:
						b, _ := json.Marshal(t)
						flat[ik] = string(b)
					}
				}
				continue
			}
		}
		flat[k] = s
	}
	text := flat["text"]
	if text == "" {
		return ChatMsg{}, false
	}
	sender := flat["sender"]
	toUs := true
	if raw, has := flat["to"]; has && strings.TrimSpace(raw) != "" && raw != "null" {
		toUs = strings.Contains(strings.ToLower(raw), strings.ToLower(agent))
	}
	return ChatMsg{Sender: sender, Text: text, ToUs: toUs}, true
}

// StartChatListener — uruchamia nasłuch (wołane z main przy agent.redis_listen=1).
// rdb=nil → no-op (Redis OFFLINE przy starcie).
func StartChatListener(rdb *redis.Client, agent string) {
	if rdb == nil {
		return
	}
	ChatFeed = make(chan ChatMsg, 16)
	go func() {
		cursorKey := "agent:chat:stream_id:" + strings.ToLower(agent)
		getCtx, getCancel := context.WithTimeout(context.Background(), 3*time.Second)
		last, _ := rdb.Get(getCtx, cursorKey).Result()
		getCancel()
		if strings.TrimSpace(last) == "" {
			last = "$" // start od TERAZ (zaległości sprzed pierwszego uruchomienia nie przetwarzamy)
		}
		for {
			// XREAD BLOCK ma własny timeout (Block); kontekst bez deadline, żeby nie uciąć bloku.
			res, err := rdb.XRead(context.Background(), &redis.XReadArgs{
				Streams: []string{"agent:chat:stream", last},
				Count:   16,
				Block:   30 * time.Second,
			}).Result()
			if err != nil {
				if err != redis.Nil {
					time.Sleep(3 * time.Second) // Redis w restarcie — nie młócimy CPU
				}
				continue
			}
			for _, s := range res {
				for _, m := range s.Messages {
					last = m.ID
					setCtx, setCancel := context.WithTimeout(context.Background(), 3*time.Second)
					_ = rdb.Set(setCtx, cursorKey, last, 0).Err()
					setCancel()
					msg, ok := parseChatEntry(m.Values, agent)
					if !ok || strings.EqualFold(msg.Sender, agent) {
						continue // puste / własne (anty-pętla)
					}
					select {
					case ChatFeed <- msg:
					default: // pełny bufor: nie blokujemy nasłuchu, wiadomość widoczna w historii streamu
						fmt.Printf("\n⚠️  [agent:chat] bufor pełny — pominięto wiadomość od %s (jest w streamie)\n", msg.Sender)
					}
				}
			}
		}
	}()
}
