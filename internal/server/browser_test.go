package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tonymmm1/go-htmx/internal/site"
)

// TestBrowserHTMXAndAppJS runs end-to-end checks of static/js/app.js, vendored
// htmx 4, indicator CSS and the production CSP against the real HTTP server in
// headless Chromium. It uses only the Go standard library (a minimal CDP
// WebSocket client) and skips cleanly when no Chromium/Chrome binary is on
// PATH or when -short is passed.
func TestBrowserHTMXAndAppJS(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping browser test in short mode")
	}
	chromeBin := findBrowserBinary()
	if chromeBin == "" {
		t.Skip("no Chromium/Chrome binary found on PATH")
	}

	previousURL := site.URL
	site.URL = "https://browser.example"
	t.Cleanup(func() { site.URL = previousURL })
	app := NewServer(testConfig()).Handler()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /_test/slow", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(300 * time.Millisecond):
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, "<p>slow</p>")
		case <-r.Context().Done():
		}
	})
	mux.HandleFunc("GET /_test/422-plain", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "bad input", http.StatusUnprocessableEntity)
	})
	mux.HandleFunc("GET /_test/422-reswap", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("HX-Reswap", "innerHTML")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = io.WriteString(w, "<p>server validation</p>")
	})
	mux.HandleFunc("GET /_test/401-location", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("HX-Location", "/about")
		w.WriteHeader(http.StatusUnauthorized)
	})
	mux.HandleFunc("GET /_test/500-oob", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("HX-Push-Url", "/should-not-push")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `<div id="oob-box" hx-swap-oob="true">POISONED</div><p>err</p>`)
	})
	mux.HandleFunc("GET /_test/429-text", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
	})
	mux.Handle("/", app)

	ts := httptest.NewServer(mux)
	defer ts.Close()

	cdp := startHeadlessChrome(t, chromeBin)
	cdp.call(t, "Page.enable", nil)
	cdp.call(t, "Runtime.enable", nil)
	cdp.call(t, "Log.enable", nil)

	cdp.call(t, "Page.navigate", map[string]any{"url": ts.URL + "/"})
	cdp.waitFor(t, `window.htmx && document.querySelectorAll("a[data-htmx-powered]").length > 0`)

	t.Run("htmx version and theme toggle", func(t *testing.T) {
		var state struct {
			Version string `json:"version"`
			Theme   string `json:"theme"`
			Saved   string `json:"saved"`
		}
		cdp.evalJSON(t, `(() => {
			document.querySelector("[data-theme-toggle]").click();
			return {
				version: window.htmx.version,
				theme: document.documentElement.dataset.theme,
				saved: localStorage.getItem("theme"),
			};
		})()`, &state)
		if state.Version != "4.0.2" {
			t.Errorf("htmx.version = %q, want 4.0.2", state.Version)
		}
		if (state.Theme != "light" && state.Theme != "dark") || state.Theme != state.Saved {
			t.Errorf("theme = %q, saved = %q, want matching light/dark", state.Theme, state.Saved)
		}
	})

	t.Run("navigation fits a narrow screen", func(t *testing.T) {
		cdp.call(t, "Emulation.setDeviceMetricsOverride", map[string]any{
			"width": 320, "height": 640, "deviceScaleFactor": 1, "mobile": true,
		})
		defer cdp.call(t, "Emulation.clearDeviceMetricsOverride", nil)
		cdp.waitFor(t, `document.documentElement.scrollWidth <= 320 &&
			[...document.querySelectorAll("header a, header button")].every(el => {
				const rect = el.getBoundingClientRect();
				return rect.width > 0 && rect.left >= 0 && rect.right <= 320;
			})`)
	})

	t.Run("boosted navigation and history back", func(t *testing.T) {
		const metadataMatches = `document.querySelector('link[rel="canonical"]')?.href === "https://browser.example" + location.pathname &&
			document.querySelector('meta[property="og:url"]')?.content === "https://browser.example" + location.pathname &&
			document.querySelector('meta[property="og:title"]')?.content === document.title &&
			document.querySelector('meta[property="og:description"]')?.content === document.querySelector('meta[name="description"]')?.content`
		cdp.eval(t, `document.querySelector('a[href="/about"]').click()`)
		cdp.waitFor(t, `location.pathname === "/about" && document.title.includes("About") && `+metadataMatches)

		cdp.eval(t, `history.back()`)
		cdp.waitFor(t, `location.pathname === "/" && document.querySelector("h1") && `+metadataMatches)
	})

	t.Run("boosted 404 HTML swaps in without toast", func(t *testing.T) {
		cdp.eval(t, `(() => {
			const a = document.createElement("a");
			a.href = "/missing";
			document.body.append(a);
			htmx.process(a);
			a.click();
		})()`)
		cdp.waitFor(t, `location.pathname === "/missing" && document.querySelector("h1")?.textContent === "Page not found"`)
		cdp.waitFor(t, `!document.querySelector('link[rel="canonical"], meta[property="og:url"]')`)
		if got := cdp.toasts(t); len(got) != 0 {
			t.Errorf("toasts = %v, want none", got)
		}
	})

	t.Run("boosted plain-text 429 stays on page and toasts", func(t *testing.T) {
		cdp.eval(t, `(() => {
			document.querySelector("#toasts").innerHTML = "";
			const a = document.createElement("a");
			a.href = "/_test/429-text";
			document.body.append(a);
			htmx.process(a);
			a.click();
		})()`)
		cdp.waitFor(t, `document.querySelectorAll("#toasts .alert").length === 1`)

		var state struct {
			Path   string   `json:"path"`
			Toasts []string `json:"toasts"`
		}
		cdp.evalJSON(t, `({ path: location.pathname, toasts: [...document.querySelectorAll("#toasts .alert span")].map(e => e.textContent) })`, &state)
		if state.Path != "/missing" {
			t.Errorf("path = %q, want /missing (URL must not be pushed on 429)", state.Path)
		}
		if want := "Request failed (429). Please try again."; len(state.Toasts) != 1 || state.Toasts[0] != want {
			t.Errorf("toasts = %v, want [%q]", state.Toasts, want)
		}
	})

	t.Run("hx-select 404 preserves target and toasts", func(t *testing.T) {
		cdp.eval(t, `(() => {
			document.querySelector("#toasts").innerHTML = "";
			const target = document.createElement("div");
			target.id = "sel-target";
			target.textContent = "ORIGINAL";
			const btn = document.createElement("button");
			btn.setAttribute("hx-get", "/missing");
			btn.setAttribute("hx-target", "#sel-target");
			btn.setAttribute("hx-select", "#nonexistent");
			document.body.append(target, btn);
			htmx.process(btn);
			btn.click();
		})()`)
		cdp.waitFor(t, `document.querySelectorAll("#toasts .alert").length === 1`)

		var state struct {
			Text   string   `json:"text"`
			Toasts []string `json:"toasts"`
		}
		cdp.evalJSON(t, `({ text: document.querySelector("#sel-target").textContent, toasts: [...document.querySelectorAll("#toasts .alert span")].map(e => e.textContent) })`, &state)
		if state.Text != "ORIGINAL" {
			t.Errorf("target text = %q, want ORIGINAL", state.Text)
		}
		if want := "Request failed (404). Please try again."; len(state.Toasts) != 1 || state.Toasts[0] != want {
			t.Errorf("toasts = %v, want [%q]", state.Toasts, want)
		}
	})

	t.Run("request timeout shows timeout toast", func(t *testing.T) {
		cdp.eval(t, `(() => {
			document.querySelector("#toasts").innerHTML = "";
			const btn = document.createElement("button");
			btn.setAttribute("hx-get", "/_test/slow");
			btn.setAttribute("hx-target", "#sel-target");
			btn.setAttribute("hx-config", JSON.stringify({ timeout: "40ms" }));
			document.body.append(btn);
			htmx.process(btn);
			btn.click();
		})()`)
		cdp.waitFor(t, `document.querySelectorAll("#toasts .alert").length === 1`)

		toasts := cdp.toasts(t)
		want := "The server took too long to respond. Please try again."
		if len(toasts) != 1 || toasts[0] != want {
			t.Errorf("toasts = %v, want [%q]", toasts, want)
		}
	})

	t.Run("direct, inherited and data-hx status attributes swap without toast", func(t *testing.T) {
		cases := []struct {
			name  string
			setup string
		}{
			{
				name: "direct hx-status:422",
				setup: `
					const b = document.createElement("button");
					b.setAttribute("hx-get", "/_test/422-plain");
					b.setAttribute("hx-status:422", "target:#sel-target swap:innerHTML");
					document.body.append(b);
					htmx.process(b);
					b.click();`,
			},
			{
				name: "inherited hx-status:422:inherited",
				setup: `
					const wrap = document.createElement("div");
					wrap.setAttribute("hx-status:422:inherited", "target:#sel-target swap:innerHTML");
					const b = document.createElement("button");
					b.setAttribute("hx-get", "/_test/422-plain");
					wrap.append(b);
					document.body.append(wrap);
					htmx.process(wrap);
					b.click();`,
			},
			{
				name: "data-hx-status:422",
				setup: `
					const b = document.createElement("button");
					b.setAttribute("hx-get", "/_test/422-plain");
					b.setAttribute("data-hx-status:422", "target:#sel-target swap:innerHTML");
					document.body.append(b);
					htmx.process(b);
					b.click();`,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				cdp.eval(t, `(() => {
					document.querySelector("#toasts").innerHTML = "";
					document.querySelector("#sel-target").textContent = "BEFORE";`+tc.setup+`
				})()`)
				cdp.waitFor(t, `document.querySelector("#sel-target").textContent.trim() === "bad input"`)
				if got := cdp.toasts(t); len(got) != 0 {
					t.Errorf("toasts = %v, want none", got)
				}
			})
		}
	})

	t.Run("server HX-Reswap on 422 swaps without toast", func(t *testing.T) {
		cdp.eval(t, `(() => {
			document.querySelector("#toasts").innerHTML = "";
			document.querySelector("#sel-target").textContent = "BEFORE";
			const b = document.createElement("button");
			b.setAttribute("hx-get", "/_test/422-reswap");
			b.setAttribute("hx-target", "#sel-target");
			document.body.append(b);
			htmx.process(b);
			b.click();
		})()`)
		cdp.waitFor(t, `document.querySelector("#sel-target").textContent.trim() === "server validation"`)
		if got := cdp.toasts(t); len(got) != 0 {
			t.Errorf("toasts = %v, want none", got)
		}
	})

	t.Run("suppressed 500 blocks OOB swap and HX-Push-Url", func(t *testing.T) {
		cdp.eval(t, `(() => {
			document.querySelector("#toasts").innerHTML = "";
			const oob = document.createElement("div");
			oob.id = "oob-box";
			oob.textContent = "SAFE";
			const b = document.createElement("button");
			b.setAttribute("hx-get", "/_test/500-oob");
			b.setAttribute("hx-target", "#sel-target");
			document.body.append(oob, b);
			htmx.process(b);
			b.click();
		})()`)
		cdp.waitFor(t, `document.querySelectorAll("#toasts .alert").length === 1`)

		var state struct {
			OOB    string   `json:"oob"`
			Path   string   `json:"path"`
			Toasts []string `json:"toasts"`
		}
		cdp.evalJSON(t, `({
			oob: document.querySelector("#oob-box").textContent,
			path: location.pathname,
			toasts: [...document.querySelectorAll("#toasts .alert span")].map(e => e.textContent),
		})`, &state)
		if state.OOB != "SAFE" {
			t.Errorf("oob-box = %q, want SAFE", state.OOB)
		}
		if state.Path == "/should-not-push" {
			t.Error("HX-Push-Url was applied on a suppressed 500 error")
		}
		if want := "Something went wrong on the server (500). Please try again."; len(state.Toasts) != 1 || state.Toasts[0] != want {
			t.Errorf("toasts = %v, want [%q]", state.Toasts, want)
		}
	})

	t.Run("server 401 with HX-Location navigates without toast", func(t *testing.T) {
		cdp.eval(t, `(() => {
			document.querySelector("#toasts").innerHTML = "";
			const b = document.createElement("button");
			b.setAttribute("hx-get", "/_test/401-location");
			b.setAttribute("hx-target", "#sel-target");
			document.body.append(b);
			htmx.process(b);
			b.click();
		})()`)
		cdp.waitFor(t, `location.pathname === "/about"`)
		if got := cdp.toasts(t); len(got) != 0 {
			t.Errorf("toasts = %v, want none", got)
		}
	})

	t.Run("indicator CSS hides idle progress bar and delays reveal", func(t *testing.T) {
		var vis struct {
			Idle  string `json:"idle"`
			Early string `json:"early"`
			Late  string `json:"late"`
			After string `json:"after"`
		}
		cdp.evalJSON(t, `(async () => {
			const el = document.querySelector("#page-progress");
			const idle = getComputedStyle(el).visibility;
			el.classList.add("htmx-request");
			await new Promise(r => setTimeout(r, 30));
			const early = getComputedStyle(el).visibility;
			await new Promise(r => setTimeout(r, 120));
			const late = getComputedStyle(el).visibility;
			el.classList.remove("htmx-request");
			const after = getComputedStyle(el).visibility;
			return { idle, early, late, after };
		})()`, &vis)
		if vis.Idle != "hidden" || vis.Early != "hidden" || vis.Late != "visible" || vis.After != "hidden" {
			t.Errorf("page-progress visibility = %+v, want {hidden hidden visible hidden}", vis)
		}
	})

	if violations := cdp.securityErrors(); len(violations) > 0 {
		t.Errorf("CSP/security errors in browser: %v", violations)
	}
	if exceptions := cdp.runtimeExceptions(); len(exceptions) > 0 {
		t.Errorf("uncaught JS exceptions in browser: %v", exceptions)
	}
}

func findBrowserBinary() string {
	if bin := os.Getenv("CHROME_BIN"); bin != "" {
		if path, err := exec.LookPath(bin); err == nil {
			return path
		}
	}
	for _, name := range []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

type cdpClient struct {
	ws         *wsConn
	mu         sync.Mutex
	nextID     int
	pending    map[int]chan cdpResponse
	secErrors  []string
	exceptions []string
	done       chan struct{}
}

type cdpResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func startHeadlessChrome(t *testing.T, chromeBin string) *cdpClient {
	t.Helper()
	userDir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, chromeBin,
		"--headless=new",
		"--no-sandbox",
		"--disable-gpu",
		"--remote-debugging-port=0",
		"--user-data-dir="+userDir,
		"about:blank",
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatalf("could not start %s: %v", chromeBin, err)
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		cancel()
		<-exited // Wait for the stderr copy to finish before reading it.
		if t.Failed() && stderr.Len() > 0 {
			t.Logf("%s stderr:\n%s", chromeBin, stderr.String())
		}
	})

	// Cold starts on CI can take several seconds. Bound both discovery steps
	// together and report a browser that exits before DevTools is ready.
	const startupTimeout = 30 * time.Second
	startup, stop := context.WithTimeout(ctx, startupTimeout)
	defer stop()
	retry := func(waitingFor string) {
		t.Helper()
		select {
		case <-exited:
			t.Fatalf("%s exited while waiting for %s (%s)", chromeBin, waitingFor, cmd.ProcessState)
		case <-startup.Done():
			t.Fatalf("%s startup timed out after %s waiting for %s", chromeBin, startupTimeout, waitingFor)
		case <-time.After(50 * time.Millisecond):
		}
	}

	// Chromium writes the chosen port to <user-data-dir>/DevToolsActivePort.
	portFile := filepath.Join(userDir, "DevToolsActivePort")
	var port string
	for {
		data, err := os.ReadFile(portFile)
		if err == nil {
			if first, _, _ := strings.Cut(string(data), "\n"); strings.TrimSpace(first) != "" {
				port = strings.TrimSpace(first)
				break
			}
		}
		retry(portFile)
	}

	req, err := http.NewRequestWithContext(startup, http.MethodGet, "http://127.0.0.1:"+port+"/json/list", nil)
	if err != nil {
		t.Fatal(err)
	}
	var wsURL string
	for {
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			var targets []struct {
				Type                 string `json:"type"`
				WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&targets)
			_ = resp.Body.Close()
			for _, target := range targets {
				if target.Type == "page" && target.WebSocketDebuggerURL != "" {
					wsURL = target.WebSocketDebuggerURL
					break
				}
			}
			if wsURL != "" {
				break
			}
		}
		retry("page target at " + req.URL.String())
	}

	ws, err := dialWebSocket(wsURL)
	if err != nil {
		t.Fatalf("connecting to CDP WebSocket: %v", err)
	}

	client := &cdpClient{
		ws:      ws,
		pending: make(map[int]chan cdpResponse),
		done:    make(chan struct{}),
	}
	go client.readLoop()
	t.Cleanup(func() {
		// Ask Chromium to exit gracefully so helper processes finish flushing
		// the profile directory before t.TempDir() removes it.
		payload, _ := json.Marshal(map[string]any{"id": 999999, "method": "Browser.close"})
		_ = ws.writeText(payload)
		select {
		case <-exited:
		case <-time.After(3 * time.Second):
			cancel()
			<-exited
		}
		_ = ws.close()
		<-client.done
	})
	return client
}

func (c *cdpClient) readLoop() {
	defer close(c.done)
	for {
		msg, err := c.ws.readText()
		if err != nil {
			return
		}
		var env struct {
			ID     int             `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(msg, &env); err != nil {
			continue
		}
		if env.ID != 0 {
			c.mu.Lock()
			ch := c.pending[env.ID]
			delete(c.pending, env.ID)
			c.mu.Unlock()
			if ch != nil {
				ch <- cdpResponse{Result: env.Result, Error: env.Error}
			}
			continue
		}
		switch env.Method {
		case "Log.entryAdded":
			var p struct {
				Entry struct {
					Source string `json:"source"`
					Text   string `json:"text"`
				} `json:"entry"`
			}
			if json.Unmarshal(env.Params, &p) == nil && p.Entry.Source == "security" {
				c.mu.Lock()
				c.secErrors = append(c.secErrors, p.Entry.Text)
				c.mu.Unlock()
			}
		case "Runtime.exceptionThrown":
			c.mu.Lock()
			c.exceptions = append(c.exceptions, string(env.Params))
			c.mu.Unlock()
		}
	}
}

func (c *cdpClient) call(t *testing.T, method string, params any) json.RawMessage {
	t.Helper()
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	ch := make(chan cdpResponse, 1)
	c.pending[id] = ch
	c.mu.Unlock()

	payload, err := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.ws.writeText(payload); err != nil {
		t.Fatalf("CDP %s write: %v", method, err)
	}

	select {
	case resp := <-ch:
		if resp.Error != nil {
			t.Fatalf("CDP %s: %s", method, resp.Error.Message)
		}
		return resp.Result
	case <-c.done:
		t.Fatalf("CDP connection closed while waiting for %s", method)
		return nil
	case <-time.After(10 * time.Second):
		t.Fatalf("CDP %s timed out", method)
		return nil
	}
}

func (c *cdpClient) evalRaw(t *testing.T, expr string) json.RawMessage {
	t.Helper()
	raw := c.call(t, "Runtime.evaluate", map[string]any{
		"expression":    expr,
		"awaitPromise":  true,
		"returnByValue": true,
	})
	var res struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatalf("decoding Runtime.evaluate: %v", err)
	}
	if res.ExceptionDetails != nil {
		t.Fatalf("JS exception in %q: %s", expr, res.ExceptionDetails.Text)
	}
	return res.Result.Value
}

func (c *cdpClient) eval(t *testing.T, expr string) {
	t.Helper()
	c.evalRaw(t, expr)
}

func (c *cdpClient) evalJSON(t *testing.T, expr string, dst any) {
	t.Helper()
	val := c.evalRaw(t, expr)
	if err := json.Unmarshal(val, dst); err != nil {
		t.Fatalf("unmarshaling JS value %s: %v", val, err)
	}
}

func (c *cdpClient) waitFor(t *testing.T, predicate string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var ok bool
		c.evalJSON(t, "Boolean("+predicate+")", &ok)
		if ok {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", predicate)
}

func (c *cdpClient) toasts(t *testing.T) []string {
	t.Helper()
	var list []string
	c.evalJSON(t, `[...document.querySelectorAll("#toasts .alert span")].map(e => e.textContent)`, &list)
	return list
}

func (c *cdpClient) securityErrors() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.secErrors...)
}

func (c *cdpClient) runtimeExceptions() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.exceptions...)
}

// wsConn is a minimal RFC 6455 client for local CDP communication (stdlib only).
type wsConn struct {
	conn net.Conn
	r    *bufio.Reader
	wmu  sync.Mutex
}

func dialWebSocket(rawURL string) (*wsConn, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	conn, err := net.DialTimeout("tcp", u.Host, 5*time.Second)
	if err != nil {
		return nil, err
	}
	var keyBytes [16]byte
	if _, err := rand.Read(keyBytes[:]); err != nil {
		_ = conn.Close()
		return nil, err
	}
	key := base64.StdEncoding.EncodeToString(keyBytes[:])

	req := fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n",
		u.RequestURI(), u.Host, key)
	if _, err := io.WriteString(conn, req); err != nil {
		_ = conn.Close()
		return nil, err
	}

	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		_ = conn.Close()
		return nil, fmt.Errorf("unexpected HTTP status %s", resp.Status)
	}
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	if got, want := resp.Header.Get("Sec-WebSocket-Accept"), base64.StdEncoding.EncodeToString(sum[:]); got != want {
		_ = conn.Close()
		return nil, fmt.Errorf("Sec-WebSocket-Accept mismatch")
	}
	return &wsConn{conn: conn, r: br}, nil
}

func (w *wsConn) close() error {
	return w.conn.Close()
}

func (w *wsConn) writeFrame(opcode byte, payload []byte) error {
	w.wmu.Lock()
	defer w.wmu.Unlock()

	var header [14]byte
	header[0] = 0x80 | opcode
	n := 2
	switch l := len(payload); {
	case l < 126:
		header[1] = 0x80 | byte(l)
	case l <= 0xffff:
		header[1] = 0x80 | 126
		binary.BigEndian.PutUint16(header[2:4], uint16(l))
		n = 4
	default:
		header[1] = 0x80 | 127
		binary.BigEndian.PutUint64(header[2:10], uint64(l))
		n = 10
	}
	var mask [4]byte
	if _, err := rand.Read(mask[:]); err != nil {
		return err
	}
	copy(header[n:n+4], mask[:])
	n += 4

	masked := make([]byte, len(payload))
	for i, b := range payload {
		masked[i] = b ^ mask[i%4]
	}
	if _, err := w.conn.Write(header[:n]); err != nil {
		return err
	}
	_, err := w.conn.Write(masked)
	return err
}

func (w *wsConn) writeText(payload []byte) error {
	return w.writeFrame(0x1, payload)
}

func (w *wsConn) readText() ([]byte, error) {
	var buf []byte
	for {
		var hdr [2]byte
		if _, err := io.ReadFull(w.r, hdr[:]); err != nil {
			return nil, err
		}
		fin := hdr[0]&0x80 != 0
		opcode := hdr[0] & 0x0f
		masked := hdr[1]&0x80 != 0
		length := uint64(hdr[1] & 0x7f)
		switch length {
		case 126:
			var ext [2]byte
			if _, err := io.ReadFull(w.r, ext[:]); err != nil {
				return nil, err
			}
			length = uint64(binary.BigEndian.Uint16(ext[:]))
		case 127:
			var ext [8]byte
			if _, err := io.ReadFull(w.r, ext[:]); err != nil {
				return nil, err
			}
			length = binary.BigEndian.Uint64(ext[:])
		}
		var mask [4]byte
		if masked {
			if _, err := io.ReadFull(w.r, mask[:]); err != nil {
				return nil, err
			}
		}
		payload := make([]byte, length)
		if _, err := io.ReadFull(w.r, payload); err != nil {
			return nil, err
		}
		if masked {
			for i := range payload {
				payload[i] ^= mask[i%4]
			}
		}
		switch opcode {
		case 0x8:
			return nil, io.EOF
		case 0x9:
			_ = w.writeFrame(0xA, payload)
		case 0xA:
		case 0x1, 0x0:
			buf = append(buf, payload...)
			if fin {
				return buf, nil
			}
		default:
			return nil, errors.New("unsupported websocket opcode")
		}
	}
}
