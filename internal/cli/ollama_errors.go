package cli

// Czytelne błędy Ollamy dla operatora — rozróżniają „serwer padł” vs „model wolno ładuje”.

import (
	"errors"
	"fmt"
	"net"
	"strings"
)

// classifyOllamaTransportError — tytuł + wskazówka (PL) bez mylenia operatora.
func classifyOllamaTransportError(err error) (title, tip string) {
	if err == nil {
		return "Ollama: nieznany błąd", "Spróbuj ponownie."
	}
	s := strings.ToLower(err.Error())

	switch {
	case strings.Contains(s, "timeout awaiting response headers"):
		return "Ollama działa — model wolno startuje (timeout nagłówków HTTP)",
			"To NIE jest padnięty serwer. Cold-load / swap VRAM / GPU zajęte. Wyślij wiadomość ponownie " +
				"albo preload: curl -s HOST/api/generate -d '{\"model\":\"MODEL\"}'. " +
				"Limit: ollama.timeout_headers_s."

	case strings.Contains(s, "connection refused"):
		return "Ollama niedostępna (connection refused)",
			"Nic nie słucha na porcie. Sprawdź, czy usługa Ollama działa i ollama.url w config.properties."

	case strings.Contains(s, "no such host"):
		return "Ollama niedostępna (nieznany host DNS)",
			"Błędna nazwa/host w ollama.url — popraw adres w config.properties."

	case strings.Contains(s, "network is unreachable") || strings.Contains(s, "no route to host"):
		return "Ollama niedostępna (sieć)",
			"Brak trasy do hosta (LAN/VPN/Tailscale). Sprawdź ping i ollama.url."

	case strings.Contains(s, "i/o timeout") && (strings.Contains(s, "dial") || strings.Contains(s, "connect")):
		return "Ollama niedostępna (timeout TCP / dial)",
			"Host nie przyjął połączenia w limicie dial. Sprawdź sieć i ollama.timeout_dial_s."

	case strings.Contains(s, "client.timeout") ||
		(strings.Contains(s, "deadline exceeded") && !strings.Contains(s, "header")):
		return "Ollama: przekroczono limit całego requestu (generacja zbyt długa)",
			"Połączenie było OK, ale odpowiedź trwała za długo. /compact albo ollama.timeout_stream_s."

	default:
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return "Ollama: timeout sieciowy",
				"Sprawdź obciążenie GPU i limity ollama.timeout_*_s. To nie zawsze znaczy, że serwer padł."
		}
		return "Ollama: błąd połączenia HTTP",
			"Sprawdź ollama.url (curl HOST/api/tags) i logi Ollamy."
	}
}

func ollamaBaseURL(chatURL string) string {
	u := strings.TrimSpace(chatURL)
	u = strings.TrimSuffix(u, "/api/chat")
	u = strings.TrimSuffix(u, "/")
	if u == "" {
		return "http://localhost:11434"
	}
	return u
}

func formatOllamaTransportError(chatURL, model string, err error) error {
	title, tip := classifyOllamaTransportError(err)
	base := ollamaBaseURL(chatURL)
	tip = strings.ReplaceAll(tip, "HOST", base)
	tip = strings.ReplaceAll(tip, "MODEL", model)
	return fmt.Errorf(
		"%s\n   URL: %s\n   Model: %s\n   Szczegół tech.: %v\n   Limity: dial=%s · headers=%s · stream=%s\n   💡 %s",
		title, chatURL, model, err,
		ollamaDialTimeout, ollamaHeaderTimeout, ollamaStreamTimeout, tip)
}

func formatOllamaHTTPError(chatURL, model string, status int, body string) error {
	body = strings.TrimSpace(body)
	if len(body) > 400 {
		body = body[:400] + "…"
	}
	title := fmt.Sprintf("Ollama odrzuciła request (HTTP %d)", status)
	tip := "Serwer odpowiedział — to nie timeout sieci. Zobacz treść błędu poniżej."
	low := strings.ToLower(body)
	switch {
	case status == 404 || strings.Contains(low, "not found") || strings.Contains(low, "pull"):
		title = fmt.Sprintf("Ollama: brak modelu %q (HTTP %d)", model, status)
		tip = "Zainstaluj model na hoście: ollama pull " + model
	case status >= 500 && (strings.Contains(low, "memory") || strings.Contains(low, "vram") || strings.Contains(low, "out of")):
		title = fmt.Sprintf("Ollama: brak pamięci GPU/RAM (HTTP %d)", status)
		tip = "Zwolnij VRAM (inny model/proces) albo wybierz mniejszy model (/model)."
	}
	if body == "" {
		body = "(puste body)"
	}
	return fmt.Errorf("%s\n   URL: %s\n   Model: %s\n   Odpowiedź: %s\n   💡 %s",
		title, chatURL, model, body, tip)
}
