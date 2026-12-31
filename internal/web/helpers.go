package web

import (
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"
)

// externalRoot honours the reverse-proxy headers the old ProxyFix setup did.
func externalRoot(r *http.Request) string {
	proto := firstHeaderValue(r.Header.Get("X-Forwarded-Proto"))
	if proto == "" {
		if r.TLS != nil {
			proto = "https"
		} else {
			proto = "http"
		}
	}
	host := firstHeaderValue(r.Header.Get("X-Forwarded-Host"))
	if host == "" {
		host = r.Host
	}
	return proto + "://" + host + "/"
}

func stashWebBase(apiURL string) string {
	base := strings.TrimRight(apiURL, "/")
	if len(base) >= len("/graphql") && strings.EqualFold(base[len(base)-len("/graphql"):], "/graphql") {
		base = base[:len(base)-len("/graphql")]
	}
	return strings.TrimRight(base, "/")
}

func appendQueryParam(rawURL, param string) string {
	if rawURL == "" || param == "" {
		return rawURL
	}
	sep := "?"
	if strings.Contains(rawURL, "?") {
		sep = "&"
	}
	return rawURL + sep + param
}

func fmtDuration(seconds int) string {
	if seconds < 0 {
		seconds = 0
	}
	h := seconds / 3600
	m := (seconds % 3600) / 60
	s := seconds % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func humanSize(n int64) string {
	if n <= 0 {
		return ""
	}
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

func basenameStem(name string) string {
	base := path.Base(name)
	ext := path.Ext(base)
	return strings.TrimSuffix(base, ext)
}

func screenLabel(screenType string) string {
	switch screenType {
	case "":
		return ""
	case "flat":
		return "2D"
	default:
		return strings.ToUpper(screenType)
	}
}

func parseForm(r *http.Request) {
	_ = r.ParseForm()
}

func formUsername(r *http.Request) string {
	return r.PostFormValue("login")
}

func formPassword(r *http.Request) string {
	return r.PostFormValue("password")
}

func hasLoginForm(r *http.Request) bool {
	return len(r.PostForm) > 0 && (r.PostForm.Has("login") || r.PostForm.Has("password"))
}

func pathEscape(s string) string {
	return url.PathEscape(s)
}
