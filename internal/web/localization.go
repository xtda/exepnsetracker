package web

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/andrew/dulcecontrol/internal/i18n"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const localeCookie = "dulce_locale"

type localizedWriter struct {
	underlying http.ResponseWriter
	status     int
	body       bytes.Buffer
}

func (w *localizedWriter) Header() http.Header { return w.underlying.Header() }
func (w *localizedWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}
func (w *localizedWriter) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.body.Write(data)
}

func (s *Server) localizeResponses(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writer := &localizedWriter{underlying: w}
		next.ServeHTTP(writer, r)
		data := writer.body.Bytes()
		locale := requestLocale(r)
		if locale == "en" && strings.HasPrefix(writer.Header().Get("Content-Type"), "text/html") && len(data) > 0 {
			if translated, err := translateHTML(data, locale); err == nil {
				data = translated
			} else {
				s.log.Warn("localize html", "error", err, "path", r.URL.Path)
			}
		}
		writer.Header().Set("Content-Length", fmt.Sprint(len(data)))
		status := writer.status
		if status == 0 {
			status = http.StatusOK
		}
		w.WriteHeader(status)
		_, _ = w.Write(data)
	})
}

func requestLocale(r *http.Request) string {
	if cookie, err := r.Cookie(localeCookie); err == nil && cookie.Value == "en" {
		return "en"
	}
	return "es"
}

func translateHTML(data []byte, locale string) ([]byte, error) {
	full := bytes.Contains(bytes.ToLower(data), []byte("<!doctype")) || bytes.Contains(bytes.ToLower(data), []byte("<html"))
	var roots []*html.Node
	if full {
		doc, err := html.Parse(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		roots = []*html.Node{doc}
	} else {
		contextNode := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
		fragment, err := html.ParseFragment(bytes.NewReader(data), contextNode)
		if err != nil {
			return nil, err
		}
		roots = fragment
	}
	for _, root := range roots {
		translateNode(root, locale, false)
	}
	var output bytes.Buffer
	for _, root := range roots {
		if err := html.Render(&output, root); err != nil {
			return nil, err
		}
	}
	return output.Bytes(), nil
}

func translateNode(node *html.Node, locale string, blocked bool) {
	if node.Type == html.ElementNode {
		blocked = blocked || node.Data == "script" || node.Data == "style"
		for i := range node.Attr {
			attribute := &node.Attr[i]
			if node.Data == "html" && attribute.Key == "lang" {
				attribute.Val = locale
				continue
			}
			if attribute.Key == "aria-label" || attribute.Key == "placeholder" || attribute.Key == "title" || attribute.Key == "label" || attribute.Key == "data-confirm" {
				attribute.Val = i18n.Translate(locale, attribute.Val)
			}
		}
	}
	if node.Type == html.TextNode && !blocked {
		trimmed := strings.TrimSpace(node.Data)
		if trimmed != "" {
			translated := i18n.Translate(locale, trimmed)
			if translated != trimmed {
				start := strings.Index(node.Data, trimmed)
				node.Data = node.Data[:start] + translated + node.Data[start+len(trimmed):]
			}
		}
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		translateNode(child, locale, blocked)
	}
}

func (s *Server) updateLanguage(w http.ResponseWriter, r *http.Request) {
	locale := r.FormValue("locale")
	if locale != "es" && locale != "en" {
		http.Error(w, "invalid language", http.StatusUnprocessableEntity)
		return
	}
	p, _ := r.Context().Value(principalKey).(principal)
	if p.User == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if err := s.store.UpdateUserLocale(r.Context(), p.User.ID, locale); err != nil {
		s.fail(w, r, err)
		return
	}
	s.setLocale(w, locale)
	target := "/dashboard"
	if referer, err := url.Parse(r.Referer()); err == nil && referer.Path != "" && (referer.Host == "" || referer.Host == r.Host) {
		target = referer.EscapedPath()
		if referer.RawQuery != "" {
			target += "?" + referer.RawQuery
		}
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (s *Server) setLocale(w http.ResponseWriter, locale string) {
	if locale != "en" {
		locale = "es"
	}
	http.SetCookie(w, &http.Cookie{Name: localeCookie, Value: locale, Path: "/", HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode, Expires: time.Now().AddDate(1, 0, 0), MaxAge: 365 * 24 * 60 * 60})
}
