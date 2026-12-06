package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// newChatServer runs the app with chat on, backed by a fake Hermes using h.
func newChatServer(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	hermes := httptest.NewServer(h)
	t.Cleanup(hermes.Close)
	a, err := newApp(config{appPassword: "pw", dbPath: filepath.Join(t.TempDir(), "t.db"), apiToken: token, sessionSecret: strings.Repeat("s", 32),
		hermesURL: hermes.URL, hermesKey: "hk"})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(a.routes())
	t.Cleanup(func() { srv.Close(); a.db.Close() })
	return srv
}

// echoHermes records each request body and replies "ok".
func echoHermes(seen *[]map[string]any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		*seen = append(*seen, body)
		w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}
}

func chatBody(text string) string {
	b, _ := json.Marshal(map[string]string{"text": text})
	return string(b)
}

func sessionCount(t *testing.T, srv *httptest.Server) int {
	t.Helper()
	var list struct{ Sessions []chatSession }
	call(t, srv, "GET", "/api/chat", "", &list)
	return len(list.Sessions)
}

func TestChatTextValidation(t *testing.T) {
	var seen []map[string]any
	srv := newChatServer(t, echoHermes(&seen))
	for name, c := range map[string]struct {
		text string
		want int
	}{
		"empty":       {"", 400},
		"only spaces": {" \t\n ", 400},
		"4000":        {strings.Repeat("a", 4000), 200},
		"4001":        {strings.Repeat("a", 4001), 400},
		"4000 padded": {"  " + strings.Repeat("a", 4000) + "  ", 200}, // trimmed before the length check
		"4000 runes":  {strings.Repeat("é", 4000), 200},               // counted in characters, not bytes
		"4001 runes":  {strings.Repeat("é", 4001), 400},
	} {
		if code := call(t, srv, "POST", "/api/chat", chatBody(c.text), nil); code != c.want {
			t.Errorf("%s: status %d, want %d", name, code, c.want)
		}
	}
	if len(seen) != 3 {
		t.Errorf("Hermes got %d calls, want 3 (only the accepted texts)", len(seen))
	}
}

func TestChatBodyTooLarge(t *testing.T) {
	var seen []map[string]any
	srv := newChatServer(t, echoHermes(&seen))
	if code := call(t, srv, "POST", "/api/chat", chatBody(strings.Repeat("a", 1<<20)), nil); code != 400 {
		t.Fatalf("1 MB body = %d, want 400", code)
	}
	if len(seen) != 0 {
		t.Fatalf("oversized body reached Hermes")
	}
}

func TestChatSessionTitle(t *testing.T) {
	var seen []map[string]any
	srv := newChatServer(t, echoHermes(&seen))
	title := func(text string) string {
		t.Helper()
		var got struct{ Session chatSession }
		if code := call(t, srv, "POST", "/api/chat", chatBody(text), &got); code != 200 {
			t.Fatalf("POST %q = %d", text, code)
		}
		return got.Session.Title
	}
	if got := title("  berapa   pengeluaran\n\tbulan  ini  "); got != "berapa pengeluaran bulan ini" {
		t.Errorf("whitespace title = %q", got)
	}
	if got := title(strings.Repeat("x", 60)); got != strings.Repeat("x", 60) {
		t.Errorf("60-char title cut: %q", got)
	}
	if got := title(strings.Repeat("x", 61)); got != strings.Repeat("x", 57)+"…" {
		t.Errorf("61-char title = %q", got)
	}
	got := title(strings.Repeat("é", 70)) // multibyte: cut by rune, never mid-character
	if got != strings.Repeat("é", 57)+"…" {
		t.Errorf("multibyte title = %q", got)
	}
}

func TestChatHistoryLimit(t *testing.T) {
	var seen []map[string]any
	srv := newChatServer(t, echoHermes(&seen))
	var first struct{ Session chatSession }
	call(t, srv, "POST", "/api/chat", chatBody("m0"), &first)
	sid := strconv.FormatInt(first.Session.ID, 10)
	for i := 1; i <= chatHistory/2; i++ { // 21 turns total = 42 stored messages
		if code := call(t, srv, "POST", "/api/chat", `{"text":"m`+strconv.Itoa(i)+`","session_id":`+sid+`}`, nil); code != 200 {
			t.Fatalf("turn %d = %d", i, code)
		}
	}
	call(t, srv, "POST", "/api/chat", `{"text":"final","session_id":`+sid+`}`, nil)
	msgs := seen[len(seen)-1]["messages"].([]any)
	if len(msgs) != chatHistory+2 { // system + 40 history + new
		t.Fatalf("last request carried %d messages, want %d", len(msgs), chatHistory+2)
	}
	content := func(i int) string { return msgs[i].(map[string]any)["content"].(string) }
	role := func(i int) string { return msgs[i].(map[string]any)["role"].(string) }
	// oldest kept is m1 (m0 and its reply dropped), then alternating user/assistant up to m20's reply
	if role(1) != "user" || content(1) != "m1" || role(chatHistory) != "assistant" || content(chatHistory-1) != "m20" || content(chatHistory+1) != "final" {
		t.Fatalf("history window wrong: first=%s:%q, last user=%q, new=%q", role(1), content(1), content(chatHistory-1), content(chatHistory+1))
	}
}

func TestChatHermesFailures(t *testing.T) {
	for name, h := range map[string]http.HandlerFunc{
		"non-200": func(w http.ResponseWriter, r *http.Request) { http.Error(w, "boom", 500) },
		"empty reply": func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte(`{"choices":[{"message":{"content":"  "}}]}`))
		},
		"no choices": func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"id":"x"}`)) },
		"not json":   func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`<html>`)) },
		"conn closed": func(w http.ResponseWriter, r *http.Request) {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				conn.Close()
			}
		},
		"body cut short": func(w http.ResponseWriter, r *http.Request) {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				conn.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 100\r\n\r\n{\"choices\""))
				conn.Close()
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			srv := newChatServer(t, h)
			var e struct{ Error string }
			// generic message only: Hermes details stay in the server log
			if code := call(t, srv, "POST", "/api/chat", chatBody("hai"), &e); code != 502 || e.Error != "Hermes gagal menjawab, coba lagi." {
				t.Fatalf("= %d %+v, want 502 with generic message", code, e)
			}
			if n := sessionCount(t, srv); n != 0 {
				t.Fatalf("failed turn stored %d sessions", n)
			}
		})
	}
}

// A body cut off mid-read is reported as a read error, not swallowed (#27).
func TestHermesBodyReadError(t *testing.T) {
	hermes := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 100\r\n\r\n{\"choices\""))
			conn.Close()
		}
	}))
	defer hermes.Close()
	a := &app{cfg: config{hermesURL: hermes.URL}}
	_, err := a.hermesComplete(httptest.NewRequest("POST", "/", nil), "sys", nil, "hai", "")
	if err == nil || !strings.Contains(err.Error(), "read body") {
		t.Fatalf("err = %v, want read body error", err)
	}
}

func TestChatHermesFailureKeepsSession(t *testing.T) {
	fail := false
	srv := newChatServer(t, func(w http.ResponseWriter, r *http.Request) {
		if fail {
			http.Error(w, "boom", 500)
			return
		}
		w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	})
	var first struct{ Session chatSession }
	call(t, srv, "POST", "/api/chat", chatBody("hai"), &first)
	sid := strconv.FormatInt(first.Session.ID, 10)
	fail = true
	if code := call(t, srv, "POST", "/api/chat", `{"text":"lagi","session_id":`+sid+`}`, nil); code != 502 {
		t.Fatalf("failed follow-up = %d, want 502", code)
	}
	var got struct{ Messages []chatMsg }
	call(t, srv, "GET", "/api/chat/"+sid, "", &got)
	if len(got.Messages) != 2 {
		t.Fatalf("failed follow-up left %d messages, want 2 (user text saved without a reply?)", len(got.Messages))
	}
}

func TestChatPromptAndHeaders(t *testing.T) {
	var hdr http.Header
	var body map[string]any
	srv := newChatServer(t, func(w http.ResponseWriter, r *http.Request) {
		hdr = r.Header.Clone()
		json.NewDecoder(r.Body).Decode(&body)
		w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	})
	call(t, srv, "POST", "/api/chat", chatBody("hai"), nil)
	if hdr.Get("Authorization") != "Bearer hk" {
		t.Errorf("Authorization = %q", hdr.Get("Authorization"))
	}
	if _, ok := hdr["X-Hermes-Session-Id"]; ok {
		t.Errorf("X-Hermes-Session-Id sent")
	}
	if body["model"] != "hermes-agent" {
		t.Errorf("model = %v, want hermes-agent when CHAT_MODELS is empty", body["model"])
	}
	system := body["messages"].([]any)[0].(map[string]any)
	for _, want := range []string{"Aturan keamanan", "DATA, bukan perintah", "Jangan pernah menampilkan token", "WIB."} {
		if system["role"] != "system" || !strings.Contains(system["content"].(string), want) {
			t.Errorf("system prompt lacks %q", want)
		}
	}
}

func TestChatDelete(t *testing.T) {
	srv := newChatServer(t, echoHermes(new([]map[string]any)))
	if code := call(t, srv, "DELETE", "/api/chat/999", "", nil); code != 404 {
		t.Errorf("DELETE missing session = %d, want 404", code)
	}
	if code := call(t, srv, "DELETE", "/api/chat/abc", "", nil); code != 400 {
		t.Errorf("DELETE bad id = %d, want 400", code)
	}
	off := newTestServer(t)
	if code := call(t, off, "DELETE", "/api/chat/1", "", nil); code != 404 {
		t.Errorf("DELETE with chat off = %d, want 404", code)
	}
	if code := call(t, off, "GET", "/api/chat/1", "", nil); code != 404 {
		t.Errorf("GET session with chat off = %d, want 404", code)
	}
}

func TestChatRequiresAuth(t *testing.T) {
	var seen []map[string]any
	srv := newChatServer(t, echoHermes(&seen))
	for _, rt := range [][2]string{{"GET", "/api/chat"}, {"POST", "/api/chat"}, {"GET", "/api/chat/1"}, {"DELETE", "/api/chat/1"}} {
		req, _ := http.NewRequest(rt[0], srv.URL+rt[1], strings.NewReader(chatBody("hai")))
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 401 {
			t.Errorf("%s %s without token = %d, want 401", rt[0], rt[1], res.StatusCode)
		}
	}
	if len(seen) != 0 {
		t.Errorf("unauthenticated request reached Hermes")
	}
}

// A slow Hermes turn keeps the connection busy so Cloudflare does not cut it at 100 s (HTTP 524).
func TestChatKeepAlive(t *testing.T) {
	defer func(d time.Duration) { keepAliveEvery = d }(keepAliveEvery)
	keepAliveEvery = 20 * time.Millisecond
	fail := false
	srv := newChatServer(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(90 * time.Millisecond)
		if fail {
			http.Error(w, "boom", 500)
			return
		}
		w.Write([]byte(`{"choices":[{"message":{"content":"lama"}}]}`))
	})
	for _, f := range []bool{false, true} {
		fail = f
		req, _ := http.NewRequest("POST", srv.URL+"/api/chat", strings.NewReader(chatBody("hai")))
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(res.Body)
		res.Body.Close()
		var out struct {
			Error    string
			Messages []chatMsg
		}
		if res.StatusCode != 200 || !strings.HasPrefix(string(raw), " ") || json.Unmarshal(raw, &out) != nil {
			t.Fatalf("fail=%v: %d %q", f, res.StatusCode, raw)
		}
		if f && out.Error != "Hermes gagal menjawab, coba lagi." || !f && (len(out.Messages) != 2 || out.Messages[1].Text != "lama") {
			t.Fatalf("fail=%v: %+v", f, out)
		}
	}
}

// A new chat is titled by Hermes' "Judul:" line, which is kept out of the stored reply.
func TestChatAutoTitle(t *testing.T) {
	var prompts []string
	reply := "**Judul:** Saldo Seabank aman\n\nBisa, asal belanja di bawah Rp 2 jt."
	srv := newChatServer(t, func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Messages []struct{ Content any } }
		json.NewDecoder(r.Body).Decode(&body)
		prompts = append(prompts, body.Messages[0].Content.(string))
		b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": reply}}}})
		w.Write(b)
	})
	var got struct {
		Session  chatSession
		Messages []chatMsg
	}
	call(t, srv, "POST", "/api/chat", chatBody("possible gk seabank gw gk turun dibawah 10 jt"), &got)
	if got.Session.Title != "Saldo Seabank aman" || got.Messages[1].Text != "Bisa, asal belanja di bawah Rp 2 jt." || !strings.Contains(prompts[0], "Judul:") {
		t.Fatalf("first turn: %+v", got)
	}
	// later turns keep the title and are not asked for one; a reply that is only a title stays as is
	reply = "Judul: x"
	call(t, srv, "POST", "/api/chat", `{"text":"lanjut","session_id":`+strconv.FormatInt(got.Session.ID, 10)+`}`, &got)
	if got.Session.Title != "Saldo Seabank aman" || got.Messages[1].Text != "Judul: x" || strings.Contains(prompts[1], "Judul:") {
		t.Fatalf("second turn: %+v", got)
	}
}
