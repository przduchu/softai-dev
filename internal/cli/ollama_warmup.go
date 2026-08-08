package cli

// Preload modelu Ollama przy starcie / zmianie /model — cold-load 14B na LAN bywa kilka–kilkanaście minut.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// WarmupOllama — /api/generate z 1 tokenem; ładuje model do VRAM i trzyma keep_alive.
func WarmupOllama(chatURL, model string) error {
	model = strings.TrimSpace(model)
	if model == "" {
		return fmt.Errorf("pusty model")
	}
	genURL := ollamaBaseURL(chatURL) + "/api/generate"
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
	fmt.Printf("⏳ Grzeję model \033[1m%s\033[0m (cold-load 14B może potrwać kilka minut)…\n", model)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d po %s", resp.StatusCode, time.Since(t0).Round(time.Second))
	}
	fmt.Printf("🔥 Model gotowy (preload %s).\n", time.Since(t0).Round(time.Second))
	return nil
}
