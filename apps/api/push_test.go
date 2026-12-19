package main

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPush(t *testing.T) {
	a, srv := newTestApp(t)

	// a phone subscribes; a non-https endpoint is refused
	if code := call(t, srv, "POST", "/api/push", `{"endpoint":"http://x","keys":{"p256dh":"a","auth":"b"}}`, nil); code != 400 {
		t.Fatalf("http endpoint = %d, want 400", code)
	}
	// exactly what Chrome's PushSubscription.toJSON() sends
	if code := call(t, srv, "POST", "/api/push", `{"endpoint":"https://fcm.googleapis.com/x","expirationTime":null,"keys":{"p256dh":"a","auth":"b"}}`, nil); code != 204 {
		t.Fatalf("browser subscription = %d, want 204", code)
	}
	a.db.Exec(`DELETE FROM push_subs`)
	if code := call(t, srv, "POST", "/api/push/test", "", nil); code != 409 {
		t.Fatalf("test push without devices = %d, want 409", code)
	}
	var k struct{ Key string }
	if call(t, srv, "GET", "/api/push", "", &k); len(k.Key) != 87 { // 65-byte uncompressed P-256 point, base64url
		t.Fatalf("vapid key %q", k.Key)
	}

	// the push service gets an encrypted, VAPID-signed message; 410 means the phone unsubscribed
	var got *http.Request
	status := 201
	svc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.WriteHeader(status)
	}))
	defer svc.Close()
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	secret := make([]byte, 16)
	rand.Read(secret)
	enc := base64.RawURLEncoding.EncodeToString
	a.db.Exec(`INSERT INTO push_subs (endpoint, user_id, p256dh, auth) VALUES (?, ?, ?, ?)`, svc.URL+"/sub", a.ownerID, enc(ua.PublicKey().Bytes()), enc(secret))

	var sent struct{ Devices int }
	if code := call(t, srv, "POST", "/api/push/test", "", &sent); code != 200 || sent.Devices != 1 || got == nil {
		t.Fatalf("test push = %d %+v, request %v", code, sent, got)
	}
	got = nil
	a.push(a.ownerID, "Transaksi tercatat", "✓ Keluar Rp25.000")
	if got == nil || got.Header.Get("Content-Encoding") != "aes128gcm" || !strings.Contains(got.Header.Get("Authorization"), "k="+k.Key) {
		t.Fatalf("push request: %+v", got)
	}
	status = 410
	a.push(a.ownerID, "x", "y")
	var n int
	a.db.QueryRow(`SELECT COUNT(*) FROM push_subs`).Scan(&n)
	if n != 0 {
		t.Fatalf("gone subscription kept: %d rows", n)
	}
}

func TestBudgetAlerts(t *testing.T) {
	a, srv := newTestApp(t)
	month := time.Now().In(wib).Format("2006-01")
	call(t, srv, "PUT", "/api/budget", `{"month":"`+month+`","category":"","amount":1000000}`, nil)
	call(t, srv, "PUT", "/api/budget", `{"month":"`+month+`","category":"Makan","amount":100000}`, nil)
	add := func(amount int64, cat string) []alert {
		x := Tx{OccurredAt: time.Now().In(wib).Format(time.RFC3339), Amount: amount, Type: "out", Category: cat, Source: "manual", Currency: "IDR"}
		if err := a.insertTx(a.ownerID, &x); err != nil {
			t.Fatal(err)
		}
		return a.budgetAlerts(a.ownerID, x)
	}
	titles := func(as []alert) string {
		var s []string
		for _, m := range as {
			s = append(s, m.Title)
		}
		return strings.Join(s, " | ")
	}
	steps := []struct {
		amount int64
		cat    string
		want   string
	}{
		{50000, "Makan", ""},                              // 50%
		{30000, "Makan", "Budget Makan sudah 80%"},        // 80%: crossed
		{10000, "Makan", ""},                              // 90%: already told
		{20000, "Makan", "Budget Makan terlampaui"},       // 110%
		{700000, "Investasi", ""},                         // outside the budget, no limit
		{700000, "Belanja", "Budget bulan ini sudah 81%"}, // 110k makan + 700k
		{200000, "Belanja", "Budget bulan ini terlampaui"},
	}
	for _, s := range steps {
		if got := titles(add(s.amount, s.cat)); got != s.want {
			t.Errorf("%d %s: alerts %q, want %q", s.amount, s.cat, got, s.want)
		}
	}
	// last month's spending doesn't alert
	old := Tx{OccurredAt: time.Now().In(wib).AddDate(0, -1, 0).Format(time.RFC3339), Amount: 999999, Type: "out", Category: "Makan"}
	if got := a.budgetAlerts(a.ownerID, old); got != nil {
		t.Errorf("past month alerted: %v", got)
	}
}
