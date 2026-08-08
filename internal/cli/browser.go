package cli

// C3 — browser_snapshot (HTTP+struktura strony) oraz browser_open (system browser, mutate/Guard).

import (
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var (
	reTitle          = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reBrowserHeading = regexp.MustCompile(`(?is)<h([1-3])[^>]*>(.*?)</h[1-3]>`)
	reAnchor         = regexp.MustCompile(`(?is)<a[^>]+href="([^"]+)"[^>]*>(.*?)</a>`)
)

func browserSnapshot(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if blocked, why := ssrfBlockedURL(rawURL); blocked {
		return fmt.Sprintf("Odmowa SSRF: %s", why)
	}
	client := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return fmt.Sprintf("Błąd: %v", err)
	}
	req.Header.Set("User-Agent", "softai-cli/2c (Janusz; browser_snapshot)")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Sprintf("Błąd sieci: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, webFetchMaxBytes+1))
	if err != nil {
		return fmt.Sprintf("Błąd odczytu: %v", err)
	}
	trunc := len(body) > webFetchMaxBytes
	if trunc {
		body = body[:webFetchMaxBytes]
	}
	html := string(body)

	title := ""
	if m := reTitle.FindStringSubmatch(html); len(m) > 1 {
		title = strings.TrimSpace(reTagStrip.ReplaceAllString(m[1], ""))
	}
	var heads []string
	for _, m := range reBrowserHeading.FindAllStringSubmatch(html, 20) {
		t := strings.TrimSpace(reTagStrip.ReplaceAllString(m[2], ""))
		if t != "" {
			heads = append(heads, fmt.Sprintf("H%s: %s", m[1], t))
		}
	}
	var links []string
	seen := map[string]bool{}
	for _, m := range reAnchor.FindAllStringSubmatch(html, 40) {
		href := strings.TrimSpace(htmlUnescape(m[1]))
		label := strings.TrimSpace(reTagStrip.ReplaceAllString(htmlUnescape(m[2]), ""))
		if href == "" || strings.HasPrefix(href, "#") || seen[href] {
			continue
		}
		seen[href] = true
		if label == "" {
			label = href
		}
		links = append(links, fmt.Sprintf("- %s → %s", label, href))
		if len(links) >= 15 {
			break
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "[browser_snapshot %d %s | %d B%s]\n", resp.StatusCode, resp.Header.Get("Content-Type"), len(body),
		map[bool]string{true: " OBCIĘTE", false: ""}[trunc])
	fmt.Fprintf(&b, "URL: %s\nTitle: %s\n", rawURL, title)
	if len(heads) > 0 {
		b.WriteString("Nagłówki:\n" + strings.Join(heads, "\n") + "\n")
	}
	if len(links) > 0 {
		b.WriteString("Linki:\n" + strings.Join(links, "\n") + "\n")
	}
	b.WriteString("\n[Snapshot tekstowy — bez silnika CDP. Interakcja: browser_open.]")
	return b.String()
}

func browserOpen(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if blocked, why := ssrfBlockedURL(rawURL); blocked {
		return fmt.Sprintf("Odmowa SSRF: %s", why)
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", rawURL)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", rawURL)
	default:
		cmd = exec.Command("xdg-open", rawURL)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Sprintf("Błąd otwarcia przeglądarki: %v", err)
	}
	_ = cmd.Process.Release()
	return fmt.Sprintf("Otwarto w systemowej przeglądarce: %s", rawURL)
}
