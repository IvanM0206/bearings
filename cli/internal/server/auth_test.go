package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// start runs the server on its real listener and returns a client that
// does not follow redirects.
func (e *testEnv) start(t *testing.T) (*http.Client, context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- e.srv.Serve(ctx) }()
	t.Cleanup(cancel)
	c := &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return c, cancel, done
}

func TestTokenFlow(t *testing.T) {
	e := newEnv(t, false)
	c, _, _ := e.start(t)
	base := e.srv.BaseURL()

	type reply struct {
		StatusCode int
		Header     http.Header
		cookies    []*http.Cookie
	}
	get := func(target string) reply {
		t.Helper()
		resp, err := c.Get(base + target)
		must(t, err)
		defer func() { _ = resp.Body.Close() }()
		_, _ = io.Copy(io.Discard, resp.Body)
		return reply{resp.StatusCode, resp.Header, resp.Cookies()}
	}

	// The printed URL carries the token on the dedicated path.
	if !strings.HasPrefix(e.srv.URL(), "http://127.0.0.1:"+strconv.Itoa(e.port)+"/auth?token=") {
		t.Fatalf("URL %q", e.srv.URL())
	}

	for _, tt := range []struct{ name, query string }{
		{"missing", ""},
		{"empty", "?token="},
		{"wrong", "?token=nope"},
		{"prefix of the right one", "?token=" + e.srv.token[:10]},
		{"right one plus a suffix", "?token=" + e.srv.token + "x"},
		{"in another parameter", "?t=" + e.srv.token},
	} {
		resp := get("/auth" + tt.query)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: status %d", tt.name, resp.StatusCode)
		}
		if resp.Header.Get("Set-Cookie") != "" {
			t.Errorf("%s: cookie set", tt.name)
		}
	}

	resp := get("/auth?token=" + e.srv.token)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); loc != "/#token="+e.srv.token {
		t.Errorf("Location %q", loc)
	}
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Error("the auth response must not be cached")
	}
	if resp.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Error("the auth response must send no Referer")
	}
	if len(resp.cookies) != 0 || resp.Header.Get("Set-Cookie") != "" {
		t.Errorf("cookie set: %v", resp.cookies)
	}

	// The API is closed without the bearer and open with it.
	if resp := get("/api/v1/info"); resp.StatusCode != 401 {
		t.Errorf("no bearer: %d", resp.StatusCode)
	}
	req, _ := http.NewRequest("GET", base+"/api/v1/info", nil)
	req.Header.Set("Authorization", "Bearer "+e.srv.token)
	resp2, err := c.Do(req)
	must(t, err)
	body, _ := io.ReadAll(resp2.Body)
	_ = resp2.Body.Close()
	if resp2.StatusCode != 200 || !strings.Contains(string(body), "Example role") {
		t.Errorf("with bearer: %d %s", resp2.StatusCode, body)
	}

	// POST to /auth is refused.
	pr, err := c.Post(base+"/auth?token="+e.srv.token, "application/json", strings.NewReader("{}"))
	must(t, err)
	_ = pr.Body.Close()
	if pr.StatusCode != 405 {
		t.Errorf("POST /auth: %d", pr.StatusCode)
	}
}

// Following the redirect as a browser does ends on the page; the token
// then authorizes the API through the Authorization header only. Mutations
// still need the origin.
func TestBrowserLikeSession(t *testing.T) {
	e := newEnv(t, false)
	_, _, _ = e.start(t)
	c := &http.Client{Timeout: 5 * time.Second}
	resp, err := c.Get(e.srv.URL())
	must(t, err)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || resp.Request.URL.RawQuery != "" || resp.Request.URL.Path != "/" {
		t.Fatalf("landed on %s (%d)", resp.Request.URL, resp.StatusCode)
	}
	if !strings.Contains(string(body), "Bearings") {
		t.Errorf("body %q", body)
	}
	do := func(method, target, bodyText string, h map[string]string) int {
		t.Helper()
		var rd io.Reader
		if bodyText != "" {
			rd = strings.NewReader(bodyText)
		}
		req, _ := http.NewRequest(method, e.srv.BaseURL()+target, rd)
		for k, v := range h {
			req.Header.Set(k, v)
		}
		resp, err := c.Do(req)
		must(t, err)
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	bearer := map[string]string{"Authorization": "Bearer " + e.srv.token}
	if got := do("GET", "/api/v1/info", "", nil); got != 401 {
		t.Errorf("API without bearer: %d", got)
	}
	if got := do("GET", "/api/v1/info", "", bearer); got != 200 {
		t.Errorf("API with bearer: %d", got)
	}
	post := map[string]string{"Authorization": "Bearer " + e.srv.token, "Content-Type": "application/json"}
	if got := do("POST", "/api/v1/sections", `{"title":"Real"}`, post); got != 403 {
		t.Errorf("mutation without Origin: %d", got)
	}
	post["Origin"] = e.origin()
	if got := do("POST", "/api/v1/sections", `{"title":"Real"}`, post); got != 201 {
		t.Errorf("mutation with Origin: %d", got)
	}
	// A request to the real listener with a foreign Host is refused.
	req, _ := http.NewRequest("GET", e.srv.BaseURL()+"/api/v1/info", nil)
	req.Header.Set("Authorization", "Bearer "+e.srv.token)
	req.Host = "evil.example"
	resp, err = c.Do(req)
	must(t, err)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusMisdirectedRequest {
		t.Errorf("foreign host on a real connection: %d", resp.StatusCode)
	}
}

// The token appears in exactly one place of any response: the Location of
// a successful /auth. No response sets a cookie, on any route.
func TestTokenNeverLeaksAndNoCookies(t *testing.T) {
	e := newEnv(t, false)
	check := func(name string, rec *httptest.ResponseRecorder, mayCarryToken bool) {
		t.Helper()
		if rec.Header().Get("Set-Cookie") != "" {
			t.Errorf("%s: Set-Cookie %q", name, rec.Header().Get("Set-Cookie"))
		}
		for k, vs := range rec.Header() {
			for _, v := range vs {
				if strings.Contains(v, e.srv.token) && (!mayCarryToken || k != "Location") {
					t.Errorf("%s: token in header %s", name, k)
				}
			}
		}
		if strings.Contains(rec.Body.String(), e.srv.token) {
			t.Errorf("%s: token in body", name)
		}
	}
	for _, rt := range e.srv.routes {
		path := concrete(rt.pattern)
		check(rt.method+" "+path, e.do(rt.method, path, map[string]any{}), false)
		check(rt.method+" "+path+" unauthenticated", e.do(rt.method, path, map[string]any{}, withoutAuth()), false)
	}
	for _, p := range []string{"/", "/index.html", "/nothing.js", "/api/v1/nope", "/api"} {
		check(p, e.do("GET", p, nil), false)
		check(p+" unauthenticated", e.do("GET", p, nil, withoutAuth()), false)
	}
	for _, q := range []string{"", "?token=wrong", "?t=" + e.srv.token} {
		check("/auth"+q+" refused", e.do("GET", "/auth"+q, nil, withoutAuth()), false)
	}
	rec := e.do("GET", "/auth?token="+e.srv.token, nil, withoutAuth())
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("auth: %d", rec.Code)
	}
	check("/auth", rec, true)
	if rec.Body.Len() != 0 {
		t.Errorf("auth body %q", rec.Body.String())
	}
}

func TestTokenGeneration(t *testing.T) {
	_, nb := buildNotebook(t)
	mk := func() *Server {
		ln, err := Listen(0)
		must(t, err)
		t.Cleanup(func() { _ = ln.Close() })
		s, err := New(ln, Config{Notebook: nb})
		must(t, err)
		return s
	}
	a, b := mk(), mk()
	if a.token == b.token {
		t.Error("two servers share a token")
	}
	// 32 random bytes in base64url without padding: 43 characters.
	if len(a.token) < 43 || strings.ContainsAny(a.token, "+/=") {
		t.Errorf("token %q is not 32 bytes of base64url", a.token)
	}
	if _, err := url.Parse(a.URL()); err != nil {
		t.Error(err)
	}
	// A failing random source is an error, never a weak token.
	ln, err := Listen(0)
	must(t, err)
	defer func() { _ = ln.Close() }()
	if _, err := New(ln, Config{Notebook: nb, Rand: strings.NewReader("short")}); err == nil {
		t.Error("short random source accepted")
	}
	if _, err := New(ln, Config{}); err == nil {
		t.Error("missing notebook accepted")
	}
}

func TestTokenEqual(t *testing.T) {
	for _, tt := range []struct {
		a, b string
		want bool
	}{
		{"abc", "abc", true},
		{"abc", "abd", false},
		{"abc", "abcd", false},
		{"", "", true},
		{"", "a", false},
	} {
		if got := tokenEqual(tt.a, tt.b); got != tt.want {
			t.Errorf("tokenEqual(%q, %q) = %v", tt.a, tt.b, got)
		}
	}
}

// Tokens are compared with crypto/subtle, never with == or bytes.Equal.
func TestTokensAreComparedInConstantTime(t *testing.T) {
	src := readFile(t, "server.go")
	if !strings.Contains(src, "subtle.ConstantTimeCompare") {
		t.Fatal("server.go does not use subtle.ConstantTimeCompare")
	}
	for _, f := range []string{"middleware.go", "server.go", "api.go"} {
		for i, line := range strings.Split(readFile(t, f), "\n") {
			if strings.Contains(line, "s.token") && (strings.Contains(line, "== s.token") || strings.Contains(line, "s.token ==") || strings.Contains(line, "s.token !=")) {
				t.Errorf("%s:%d compares the token with ==: %s", f, i+1, line)
			}
		}
	}
	entries, err := os.ReadDir(".")
	must(t, err)
	for _, en := range entries {
		if strings.HasSuffix(en.Name(), ".go") && !strings.HasSuffix(en.Name(), "_test.go") {
			if strings.Contains(readFile(t, en.Name()), "bytes.Equal") {
				t.Errorf("%s uses bytes.Equal", en.Name())
			}
		}
	}
}

func TestGracefulShutdown(t *testing.T) {
	e := newEnv(t, false)
	c, cancel, done := e.start(t)
	resp, err := c.Get(e.srv.BaseURL() + "/")
	must(t, err)
	_ = resp.Body.Close()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Serve returned %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not stop")
	}
	if resp, err := c.Get(e.srv.BaseURL() + "/"); err == nil {
		_ = resp.Body.Close()
		t.Error("server still answers after shutdown")
	}
}
