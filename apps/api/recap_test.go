package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func seedRecap(t *testing.T, srv *httptest.Server) {
	t.Helper()
	tx := func(day, typ, cat, merchant string, amount int) {
		b := `{"occurred_at":"` + day + `T12:00:00+07:00","amount":` + strconv.Itoa(amount) + `,"type":"` + typ +
			`","category":"` + cat + `","merchant":"` + merchant + `","source":"manual"}`
		if code := call(t, srv, "POST", "/api/transactions", b, nil); code != 201 {
			t.Fatalf("seed %s %s: %d", day, cat, code)
		}
	}
	// 10 days of history: Makan Rp50.000/day, Transport Rp20.000/day
	for d := 1; d <= 10; d++ {
		day := "2026-12-" + strconv.Itoa(100 + d)[1:]
		tx(day, "out", "Makan", "Warteg", 50000)
		tx(day, "out", "Transport", "Gojek", 20000)
	}
	tx("2026-12-11", "out", "Makan", "Sushi", 180000)
	tx("2026-12-11", "out", "Makan", "Kopi", 20000)
	tx("2026-12-11", "out", "Transport", "Gojek", 20000)
	tx("2026-12-11", "out", "Investasi", "Bibit", 100000)
	tx("2026-12-11", "in", "Gaji", "Kantor", 500000)
	if code := call(t, srv, "PUT", "/api/budget", `{"month":"2026-12","category":"Makan","amount":800000}`, nil); code != 204 {
		t.Fatalf("budget: %d", code)
	}
}

func TestRecapData(t *testing.T) {
	a, srv := newTestApp(t)
	seedRecap(t, srv)
	var got struct {
		Date  string
		Count int
		Spend int64
		Text  string
		Tips  []string
	}
	if code := call(t, srv, "GET", "/api/recap?date=2026-12-11", "", &got); code != 200 {
		t.Fatalf("GET /api/recap = %d", code)
	}
	if got.Count != 5 || got.Spend != 220000 {
		t.Fatalf("count/spend = %d/%d", got.Count, got.Spend)
	}
	for _, want := range []string{
		"Rekap Jumat, 11 Des 2026",
		"Keluar Rp220.000 (rata-rata 10 hari: Rp70.000/hari, +214%) · 5 transaksi",
		"Masuk Rp500.000 · Investasi Rp100.000",
		"- Makan Rp200.000 (91%) · biasanya Rp50.000/hari",
		"Terbesar: Rp180.000 · Makan · Sushi",
		"- Makan Rp700.000 dari Rp800.000 (88%)",
		"sisa 20 hari",
	} {
		if !strings.Contains(got.Text, want) {
			t.Errorf("text lacks %q:\n%s", want, got.Text)
		}
	}
	if len(got.Tips) != 3 || !strings.HasPrefix(got.Tips[0], "Budget Makan tinggal Rp100.000, sekitar Rp5.000/hari") ||
		!strings.HasPrefix(got.Tips[1], "Makan hari ini Rp200.000, 4.0x") || !strings.HasPrefix(got.Tips[2], "Total pengeluaran hari ini 214%") {
		t.Errorf("tips: %q", got.Tips)
	}

	// an empty day: no categories, no tips; another account sees none of the owner's data
	if code := call(t, srv, "GET", "/api/recap?date=2026-12-12", "", &got); code != 200 || got.Count != 0 || len(got.Tips) != 0 ||
		!strings.Contains(got.Text, "Belum ada transaksi") {
		t.Errorf("empty day: %d %+v", code, got)
	}
	budi, _ := addUser(a.db, "budi", "pw2")
	if d, _ := a.recapData(budi, "2026-12-11"); d.Count != 0 {
		t.Errorf("budi sees the owner's day: %+v", d)
	}
	if code := call(t, srv, "GET", "/api/recap?date=11-12-2026", "", nil); code != 400 {
		t.Errorf("bad date = %d", code)
	}
}

func TestRecapTelegram(t *testing.T) {
	sent := make(chan string, 4)
	tg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		sent <- r.Form.Get("text")
	}))
	defer tg.Close()
	var prompts []string
	hermesReply := "- Makan lagi tinggi, besok masak sendiri."
	hermes := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Messages []struct{ Content string } }
		json.NewDecoder(r.Body).Decode(&body)
		prompts = append(prompts, body.Messages[0].Content)
		if hermesReply == "" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": hermesReply}}}})
	}))
	defer hermes.Close()
	a, err := newApp(config{dbPath: filepath.Join(t.TempDir(), "t.db"), apiToken: token, appPassword: "pw", sessionSecret: strings.Repeat("s", 32),
		tgAPI: tg.URL, tgToken: "1:ENVENVENVENVENVENVENVENV", tgChat: "42", hermesURL: hermes.URL})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(a.routes())
	defer func() { srv.Close(); a.db.Close() }()
	seedRecap(t, srv)
	ctx := context.Background()

	if ok, err := a.sendRecap(ctx, a.ownerID, "2026-12-11", false); !ok || err != nil {
		t.Fatalf("sendRecap: %v %v", ok, err)
	}
	if m := <-sent; !strings.Contains(m, "Rekap Jumat") || !strings.HasSuffix(m, "Saran:\n"+hermesReply) {
		t.Errorf("message with Hermes tips:\n%s", m)
	}
	if len(prompts) != 1 || !strings.Contains(prompts[0], "rekap harian") || !strings.Contains(prompts[0], "Aturan keamanan") {
		t.Errorf("Hermes prompt: %q", prompts)
	}

	hermesReply = "" // Hermes down: the rule-based tips go out instead
	a.sendRecap(ctx, a.ownerID, "2026-12-11", false)
	if m := <-sent; !strings.Contains(m, "Saran:\n- Budget Makan tinggal") {
		t.Errorf("message with rule tips:\n%s", m)
	}

	// the daily run skips an empty day and accounts without Telegram
	if ok, _ := a.sendRecap(ctx, a.ownerID, "2026-12-12", false); ok {
		t.Error("empty day was sent")
	}
	budi, _ := addUser(a.db, "budi", "pw2")
	if ok, _ := a.sendRecap(ctx, budi, "2026-12-11", true); ok {
		t.Error("budi without Telegram was sent")
	}
	if code := call(t, srv, "POST", "/api/recap/send?date=2026-12-12", "", nil); code != 202 {
		t.Fatalf("POST /api/recap/send = %d", code)
	}
	if m := <-sent; !strings.Contains(m, "Belum ada transaksi") || strings.Contains(m, "Saran") {
		t.Errorf("manual send of an empty day:\n%s", m)
	}
}
