package cli

// Preload modelu Ollama przy starcie / zmianie /model — z spinnerem i paskiem czasu.
// Prompt REPL pojawia się dopiero po zakończeniu (wywołujący czeka na return).

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// WarmupOllama — ładuje model do VRAM; blokuje aż gotowy (albo błąd).
// UI: kręciołek + pasek upływu czasu + faza (co się dzieje).
func WarmupOllama(chatURL, model string) error {
	model = strings.TrimSpace(model)
	if model == "" {
		return fmt.Errorf("pusty model")
	}
	host := ollamaBaseURL(chatURL)

	// Szybka ścieżka: model już w VRAM.
	if loaded, name := ollamaModelLoaded(host, model); loaded {
		fmt.Printf("🔥 Model \033[1m%s\033[0m już w VRAM — pomijam preload.\n", name)
		return nil
	}

	genURL := host + "/api/generate"
	body, _ := json.Marshal(map[string]interface{}{
		"model":      model,
		"prompt":     "ok",
		"stream":     false,
		"keep_alive": "60m",
		"options":    map[string]interface{}{"num_predict": 1},
	})
	client := &http.Client{
		Timeout: 20 * time.Minute,
		Transport: &http.Transport{
			ResponseHeaderTimeout: 18 * time.Minute,
		},
	}
	req, err := http.NewRequest(http.MethodPost, genURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	t0 := time.Now()
	stopSpin := make(chan struct{})
	go runWarmupSpinner(stopSpin, model, host, t0)

	resp, err := client.Do(req)
	close(stopSpin)
	// wyczyść linię spinnera
	fmt.Fprint(os.Stdout, "\r\033[K")

	if err != nil {
		return fmt.Errorf("%w (po %s)", err, time.Since(t0).Round(time.Second))
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d po %s", resp.StatusCode, time.Since(t0).Round(time.Second))
	}
	fmt.Printf("✅ Model \033[1m%s\033[0m załadowany (%s) — możesz pisać.\n", model, time.Since(t0).Round(time.Second))
	return nil
}

func runWarmupSpinner(stop <-chan struct{}, model, host string, t0 time.Time) {
	// estymata wizualna (nie z Ollamy) — pasek „upływu”, nie prawdziwy %
	const expectSec = 180.0 // ~3 min typowy cold-load; potem pasek pulsuje na 95%
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	i := 0
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			elapsed := time.Since(t0)
			sec := elapsed.Seconds()
			pct := sec / expectSec
			if pct > 0.95 {
				pct = 0.95
			}
			bar := progressBar(pct, 24)
			phase := warmupPhase(elapsed, model)
			spin := spinnerFrames[i%len(spinnerFrames)]
			i++
			// jedna linia, nadpisywana
			msg := fmt.Sprintf(
				"\r%s \033[1;36mPreload\033[0m \033[1m%s\033[0m → %s  %s %3.0f%%  %s  %s",
				spin, model, strings.TrimPrefix(host, "http://"),
				bar, pct*100, formatMMSS(elapsed), phase,
			)
			if len(msg) > 118 {
				// unikaj zawijania w wąskim terminalu — przytnij fazę
				msg = msg[:115] + "…"
			}
			fmt.Fprint(os.Stdout, msg)
		}
	}
}

func warmupPhase(elapsed time.Duration, model string) string {
	switch {
	case elapsed < 8*time.Second:
		return "łączenie z Ollamą…"
	case elapsed < 45*time.Second:
		return "czytanie wag z dysku…"
	case elapsed < 3*time.Minute:
		return fmt.Sprintf("ładowanie do VRAM (%s)…", shortModel(model))
	case elapsed < 8*time.Minute:
		return "nadal ładuję — duży model / wolny dysk / swap GPU…"
	default:
		return "bardzo długi cold-load — sprawdź Ollamę na hoście jeśli >15 min"
	}
}

func shortModel(m string) string {
	if i := strings.LastIndex(m, ":"); i >= 0 && i+1 < len(m) {
		return m[i+1:] // 14b / 7b
	}
	return m
}

func progressBar(pct float64, width int) string {
	if width < 4 {
		width = 4
	}
	filled := int(pct * float64(width))
	if filled > width {
		filled = width
	}
	if filled < 0 {
		filled = 0
	}
	return "[" + strings.Repeat("█", filled) + strings.Repeat("░", width-filled) + "]"
}

func formatMMSS(d time.Duration) string {
	sec := int(d.Seconds())
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

// ollamaModelLoaded — czy model (lub bliski tag) jest już w /api/ps.
func ollamaModelLoaded(host, want string) (bool, string) {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(host + "/api/ps")
	if err != nil {
		return false, ""
	}
	defer resp.Body.Close()
	var ps struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if json.NewDecoder(resp.Body).Decode(&ps) != nil {
		return false, ""
	}
	want = strings.ToLower(want)
	for _, m := range ps.Models {
		n := strings.ToLower(m.Name)
		if n == want || strings.HasPrefix(n, want) || strings.HasPrefix(want, n) {
			return true, m.Name
		}
		// qwen2.5-coder:14b vs qwen2.5-coder:14b-instruct …
		if strings.Contains(n, "14b") && strings.Contains(want, "14b") &&
			strings.Contains(n, "coder") == strings.Contains(want, "coder") {
			return true, m.Name
		}
		if strings.Contains(n, "7b") && strings.Contains(want, "7b") &&
			!strings.Contains(want, "14") {
			return true, m.Name
		}
	}
	return false, ""
}
