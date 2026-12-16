package main

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPush(t *testing.T) {
	a, srv := newTestApp(t)

	// a phone subscribes; a non-https endpoint is refused
	if code := call(t, srv, "POST", "/api/push", `{"endpoint":"http://x","keys":{"p256dh":"a","auth":"b"}}`, nil); code != 400 {
		t.Fatalf("http endpoint = %d, want 400", code)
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
