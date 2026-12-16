-- Web Push: browsers/phones that asked for app notifications (Perangkat → Notifikasi).
-- A push service answering 404/410 means the subscription is gone; that row is deleted.
CREATE TABLE push_subs (
  endpoint TEXT PRIMARY KEY,
  user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  p256dh   TEXT NOT NULL,
  auth     TEXT NOT NULL
);
