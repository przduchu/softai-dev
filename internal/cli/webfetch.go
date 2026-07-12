package cli

// [#18 CLI-parity] web_fetch — komunikacja ze światem: URL -> tekst do analizy.
// Bezpieczniki: timeout 20s, limit 256KB, tylko http/https, wynik wraca rolą tool (dane, nie polecenia).

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const webFetchMaxBytes = 256 * 1024

var (
	reScriptStyle = regexp.MustCompile(`(?is)<(script|style|noscript)[^>]*>.*?</(script|style|noscript)>`)
	reTags        = regexp.MustCompile(`(?s)<[^>]*>`)
	reBlankLines  = regexp.MustCompile(`\n{3,}`)
	reHeading     = regexp.MustCompile(`(?is)<(h[1-6])[^>]*>(.*?)</h[1-6]>`)
	reEntities    = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'", "&nbsp;", " ")
)

func webFetch(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "Błąd: wymagany pełny URL http(s)://…"
	}

	client := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequest("GET", u.String(), nil)
	if err != nil {
		return fmt.Sprintf("Błąd: %v", err)
	}
	req.Header.Set("User-Agent", "softai-cli/1.0 (Janusz; lokalny agent dev)")
	req.Header.Set("Accept", "text/html,application/json,text/plain,*/*")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Sprintf("Błąd sieci: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, webFetchMaxBytes+1))
	if err != nil {
		return fmt.Sprintf("Błąd odczytu: %v", err)
	}
	truncated := len(body) > webFetchMaxBytes
	if truncated {
		body = body[:webFetchMaxBytes]
	}

	ct := resp.Header.Get("Content-Type")
	text := string(body)
	if strings.Contains(ct, "text/html") || strings.HasPrefix(strings.TrimSpace(text), "<") {
		// nagłówki H1-H6 -> markdown (zachowujemy strukturę), potem strip tagów
		text = reHeading.ReplaceAllString(text, "\n\n## $2\n")
		text = reScriptStyle.ReplaceAllString(text, " ")
		text = reTags.ReplaceAllString(text, " ")
		text = reEntities.Replace(text)
		var lines []string
		for _, ln := range strings.Split(text, "\n") {
			if t := strings.TrimSpace(ln); t != "" {
				lines = append(lines, t)
			}
		}
		text = strings.Join(lines, "\n")
		text = reBlankLines.ReplaceAllString(text, "\n\n")
	}

	head := fmt.Sprintf("[%d %s | %s | %d B%s]\n", resp.StatusCode, http.StatusText(resp.StatusCode), ct, len(body),
		map[bool]string{true: " OBCIĘTE", false: ""}[truncated])
	return head + text
}
