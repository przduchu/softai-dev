package cli

// [#18 CLI-parity] web_fetch — komunikacja ze światem: URL -> tekst do analizy.
// Bezpieczniki: timeout 20s, limit 256KB, tylko http/https, SSRF (loopback/link-local/metadata),
// wynik wraca rolą tool (dane, nie polecenia).

import (
	"fmt"
	"io"
	"net"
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

// blockedHostnames — nazwy bez DNS (albo znane cele metadata), zablokowane z góry.
var blockedHostnames = map[string]bool{
	"localhost":                 true,
	"metadata":                  true,
	"metadata.google.internal":  true,
	"metadata.goog":             true,
	"instance-data":             true,
}

// isBlockedIP — loopback, link-local (w tym 169.254.169.254), unspecified.
func isBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	return ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}

// ssrfBlockedURL — true gdy host/IP jest celem SSRF (localhost, link-local, metadata).
// Eksportowane pośrednio przez testy w tym pakiecie.
func ssrfBlockedURL(raw string) (bool, string) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return true, "niepoprawny URL"
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return true, "tylko http/https"
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return true, "pusty host"
	}
	if blockedHostnames[host] || strings.HasSuffix(host, ".localhost") {
		return true, "zablokowany host: " + host
	}
	// Literał IP w URL
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIP(ip) {
			return true, "zablokowany adres IP: " + host
		}
		return false, ""
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		return true, "DNS: " + err.Error()
	}
	if len(ips) == 0 {
		return true, "DNS: brak rekordów A/AAAA"
	}
	for _, ip := range ips {
		if isBlockedIP(ip) {
			return true, "host resolvuje do zablokowanego IP: " + ip.String()
		}
	}
	return false, ""
}

func webFetch(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "Błąd: wymagany pełny URL http(s)://…"
	}
	if blocked, why := ssrfBlockedURL(u.String()); blocked {
		return fmt.Sprintf("Odmowa SSRF: %s", why)
	}

	client := &http.Client{
		Timeout: 20 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("za dużo przekierowań")
			}
			if blocked, why := ssrfBlockedURL(req.URL.String()); blocked {
				return fmt.Errorf("redirect SSRF: %s", why)
			}
			return nil
		},
	}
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
