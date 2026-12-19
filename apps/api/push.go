package main

import (
	"crypto/ecdh"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/SherClockHolmes/webpush-go"
)

// vapidKeys derives the Web Push signing key from SESSION_SECRET, like the Telegram token key,
// so there is nothing extra to store. A new SESSION_SECRET means phones must turn notifications on again.
func (a *app) vapidKeys() (pub, priv string) {
	d := sha256.Sum256([]byte("kantong-vapid:" + a.cfg.sessionSecret))
	k, err := ecdh.P256().NewPrivateKey(d[:])
	if err != nil { // d out of the curve's range: odds about 2^-32
		return "", ""
	}
	enc := base64.RawURLEncoding.EncodeToString
	return enc(k.PublicKey().Bytes()), enc(d[:])
}

func (a *app) getPush(w http.ResponseWriter, r *http.Request) {
	pub, _ := a.vapidKeys()
	writeJSON(w, http.StatusOK, map[string]string{"key": pub})
}

type pushSub struct {
	Endpoint       string `json:"endpoint"`
	ExpirationTime any    `json:"expirationTime"` // sent by toJSON(), usually null; unused
	Keys           struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// postPush stores this device's subscription (PushSubscription.toJSON()) for the signed-in account.
func (a *app) postPush(w http.ResponseWriter, r *http.Request) {
	var s pushSub
	if !decode(w, r, &s) {
		return
	}
	if !strings.HasPrefix(s.Endpoint, "https://") || s.Keys.P256dh == "" || s.Keys.Auth == "" {
		writeErr(w, http.StatusBadRequest, "endpoint (https) and keys.p256dh, keys.auth are required")
		return
	}
	if _, err := a.db.Exec(`INSERT INTO push_subs (endpoint, user_id, p256dh, auth) VALUES (?, ?, ?, ?)
		ON CONFLICT(endpoint) DO UPDATE SET user_id = excluded.user_id, p256dh = excluded.p256dh, auth = excluded.auth`,
		s.Endpoint, userID(r), s.Keys.P256dh, s.Keys.Auth); err != nil {
		a.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *app) deletePush(w http.ResponseWriter, r *http.Request) {
	var s pushSub
	if !decode(w, r, &s) {
		return
	}
	a.db.Exec(`DELETE FROM push_subs WHERE endpoint = ? AND user_id = ?`, s.Endpoint, userID(r))
	w.WriteHeader(http.StatusNoContent)
}

// postPushTest sends a test notification to every device of the caller that turned them on.
func (a *app) postPushTest(w http.ResponseWriter, r *http.Request) {
	uid := userID(r)
	var n int
	a.db.QueryRow(`SELECT COUNT(*) FROM push_subs WHERE user_id = ?`, uid).Scan(&n)
	if n == 0 {
		writeErr(w, http.StatusConflict, "Belum ada perangkat dengan notifikasi aktif.")
		return
	}
	a.push(uid, "Tes notifikasi", "Notifikasi Kantong sudah aktif.")
	writeJSON(w, http.StatusOK, map[string]int{"devices": n})
}

// push shows a notification on every device of uid that turned them on. Best effort: failures are logged.
func (a *app) push(uid int64, title, body string) {
	pub, priv := a.vapidKeys()
	rows, err := a.db.Query(`SELECT endpoint, p256dh, auth FROM push_subs WHERE user_id = ?`, uid)
	if err != nil || pub == "" {
		return
	}
	var subs []webpush.Subscription
	for rows.Next() {
		var s webpush.Subscription
		if rows.Scan(&s.Endpoint, &s.Keys.P256dh, &s.Keys.Auth) == nil {
			subs = append(subs, s)
		}
	}
	rows.Close()
	msg, _ := json.Marshal(map[string]string{"title": title, "body": body})
	for _, s := range subs {
		res, err := webpush.SendNotification(msg, &s, &webpush.Options{
			Subscriber:      "https://github.com/Mqdd27/Kantong", // VAPID contact: Apple answers 403 BadJwtToken to a fake mailto
			VAPIDPublicKey:  pub,
			VAPIDPrivateKey: priv,
			TTL:             24 * 60 * 60,
			Urgency:         webpush.UrgencyHigh,
		})
		if err != nil {
			slog.Warn("push", "user", uid, "err", err)
			continue
		}
		reason, _ := io.ReadAll(io.LimitReader(res.Body, 200))
		res.Body.Close()
		switch {
		case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
			a.db.Exec(`DELETE FROM push_subs WHERE endpoint = ?`, s.Endpoint)
		case res.StatusCode >= 300:
			slog.Warn("push", "user", uid, "status", res.StatusCode, "host", strings.SplitN(s.Endpoint, "/", 4)[2], "reason", string(reason))
		}
	}
}
