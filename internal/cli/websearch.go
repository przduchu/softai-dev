package cli

// C2 — web_search: DuckDuckGo HTML (bez klucza API), cross-OS.

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const webSearchMaxResults = 8

var (
	reDDGResult  = regexp.MustCompile(`(?s)<a[^>]*class="[^"]*result__a[^"]*"[^>]*href="([^"]+)"[^>]*>(.*?)</a>`)
	reDDGSnippet = regexp.MustCompile(`(?s)<a[^>]*class="[^"]*result__snippet[^"]*"[^>]*>(.*?)</a>|<td[^>]*class="[^"]*result__snippet[^"]*"[^>]*>(.*?)</td>`)
	reTagStrip   = regexp.MustCompile(`(?s)<[^>]+>`)
)

func webSearch(query string) string {
	query = strings.TrimSpace(query)
	if query == "" {
		return "Błąd: puste query."
	}
	u := "https://html.duckduckgo.com/html/?q=" + url.QueryEscape(query)
	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return fmt.Sprintf("Błąd: %v", err)
	}
	req.Header.Set("User-Agent", "softai-cli/2c (Janusz; web_search)")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Sprintf("Błąd sieci: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return fmt.Sprintf("Błąd odczytu: %v", err)
	}
	html := string(body)
	matches := reDDGResult.FindAllStringSubmatch(html, webSearchMaxResults*2)
	if len(matches) == 0 {
		return fmt.Sprintf("Brak wyników web_search dla %q (DDG HTML). Spróbuj web_fetch na konkretny URL.", query)
	}
	var lines []string
	seen := map[string]bool{}
	for _, m := range matches {
		if len(lines) >= webSearchMaxResults {
			break
		}
		href := htmlUnescape(m[1])
		title := strings.TrimSpace(reTagStrip.ReplaceAllString(htmlUnescape(m[2]), ""))
		if href == "" || seen[href] {
			continue
		}
		// DDG czasem owija redirect uddg=
		if strings.Contains(href, "uddg=") {
			if u2, err := url.Parse(href); err == nil {
				if real := u2.Query().Get("uddg"); real != "" {
					href, _ = url.QueryUnescape(real)
				}
			}
		}
		if blocked, why := ssrfBlockedURL(href); blocked {
			_ = why
			continue
		}
		seen[href] = true
		lines = append(lines, fmt.Sprintf("%d. %s\n   %s", len(lines)+1, title, href))
	}
	if len(lines) == 0 {
		return fmt.Sprintf("Wyniki odfiltrowane (SSRF) dla %q.", query)
	}
	return fmt.Sprintf("web_search %q — %d wyników (potem web_fetch / browser_snapshot na URL):\n%s",
		query, len(lines), strings.Join(lines, "\n"))
}

func htmlUnescape(s string) string {
	r := strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'", "&nbsp;", " ")
	return r.Replace(s)
}
