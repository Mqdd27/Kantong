package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// ISO 4217 codes, plus coin symbols for crypto assets (BTC, USDT, 1INCH).
var currencyRe = regexp.MustCompile(`^[A-Z0-9]{2,10}$`)

func normCurrency(c string) (string, bool) {
	c = strings.ToUpper(strings.TrimSpace(c))
	if c == "" {
		c = "IDR"
	}
	return c, currencyRe.MatchString(c)
}

type fxMiss struct {
	at  time.Time
	err error
}

// idrRate is lookupRate with failures remembered for 15 minutes, so a currency with no rate
// (or a rate API outage) doesn't cost an outbound request on every /assets call.
func (a *app) idrRate(ctx context.Context, cur, date string) (float64, error) {
	key := cur + " " + date
	if v, ok := a.fxMisses.Load(key); ok && time.Since(v.(fxMiss).at) < 15*time.Minute {
		return 0, v.(fxMiss).err
	}
	r, err := a.lookupRate(ctx, cur, date)
	if err != nil && ctx.Err() == nil { // a cancelled request says nothing about the rate API
		a.fxMisses.Store(key, fxMiss{time.Now(), err})
	}
	return r, err
}

// lookupRate returns how many IDR one unit of cur was worth on date (YYYY-MM-DD).
// Rates come from frankfurter.dev (ECB data) and are cached per requested date.
// ponytail: ECB has no weekend rates; frankfurter returns the previous business day, which is fine here.
func (a *app) lookupRate(ctx context.Context, cur, date string) (float64, error) {
	if cur == "IDR" {
		return 1, nil
	}
	if cur == "XAU" {
		return a.goldRate(ctx)
	}
	today := time.Now().In(wib).Format(time.DateOnly)
	if date == "" || date > today {
		date = today
	}
	var r float64
	if err := a.db.QueryRowContext(ctx, `SELECT idr FROM fx_rates WHERE date = ? AND currency = ?`, date, cur).Scan(&r); err == nil {
		return r, nil
	}

	path := date
	if date == today {
		path = "latest"
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", a.cfg.fxURL+"/v1/"+path+"?base=IDR", nil)
	if err != nil {
		return 0, fmt.Errorf("fx request: %w", err)
	}
	req.Header.Set("User-Agent", "kantong")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("fx fetch: %w", err)
	}
	defer res.Body.Close()
	var body struct {
		Rates map[string]float64 `json:"rates"`
	}
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&body) != nil {
		return 0, fmt.Errorf("fx fetch: HTTP %d", res.StatusCode)
	}
	for c, perIDR := range body.Rates {
		if perIDR > 0 {
			a.db.ExecContext(ctx, `INSERT OR REPLACE INTO fx_rates (date, currency, idr) VALUES (?, ?, ?)`, date, c, 1/perIDR)
		}
	}
	if per := body.Rates[cur]; per > 0 {
		return 1 / per, nil
	}
	if r, err := a.cryptoRate(ctx, cur); err == nil { // not a fiat currency: maybe a coin
		return r, nil
	}
	return 0, fmt.Errorf("no exchange rate for %s", cur)
}

// cryptoPriceAt returns IDR per coin at t: the close of the last Indodax 15-minute candle at or
// before t. A purchase recorded with only its rupiah amount gets its coins from this.
// ponytail: exchange last-trade price, not the user's actual fill (spread, fees ignored).
func (a *app) cryptoPriceAt(ctx context.Context, coin string, t time.Time) (float64, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	u := fmt.Sprintf("%s/tradingview/history_v2?symbol=%sIDR&tf=15&from=%d&to=%d", a.cfg.cryptoURL, coin, t.Add(-time.Hour).Unix(), t.Unix())
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return 0, fmt.Errorf("crypto request: %w", err)
	}
	req.Header.Set("User-Agent", "kantong")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("crypto fetch: %w", err)
	}
	defer res.Body.Close()
	var candles []struct {
		Time  int64
		Close float64
	}
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&candles) != nil {
		return 0, fmt.Errorf("crypto fetch %s: HTTP %d", coin, res.StatusCode)
	}
	for i := len(candles) - 1; i >= 0; i-- {
		if candles[i].Time <= t.Unix() && candles[i].Close > 0 {
			return candles[i].Close, nil
		}
	}
	return 0, fmt.Errorf("no %s price at %s", coin, t.Format(time.RFC3339))
}

// cryptoRate returns IDR per coin from the Indodax public ticker, cached per day under today's date,
// so the idrRate cache lookup finds it next time.
// ponytail: one price per day and no history (past dates use today); cache per hour if that drifts too much.
func (a *app) cryptoRate(ctx context.Context, coin string) (float64, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", a.cfg.cryptoURL+"/api/ticker/"+strings.ToLower(coin)+"idr", nil)
	if err != nil {
		return 0, fmt.Errorf("crypto request: %w", err)
	}
	req.Header.Set("User-Agent", "kantong")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("crypto fetch: %w", err)
	}
	defer res.Body.Close()
	var body struct {
		Ticker struct {
			Last float64 `json:"last,string"`
		} `json:"ticker"`
	}
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&body) != nil || body.Ticker.Last <= 0 {
		return 0, fmt.Errorf("crypto fetch %s: HTTP %d", coin, res.StatusCode)
	}
	a.db.ExecContext(ctx, `INSERT OR REPLACE INTO fx_rates (date, currency, idr) VALUES (?, ?, ?)`,
		time.Now().In(wib).Format(time.DateOnly), coin, body.Ticker.Last)
	return body.Ticker.Last, nil
}

// goldRate returns IDR per gram of gold (Kantong's "XAU" balance is grams), from the
// gold-api.com spot price in USD per troy ounce, cached per day.
// ponytail: spot price, so it sits a few % above dealer buyback (Pegadaian/Antam); no history, past dates use today.
func (a *app) goldRate(ctx context.Context) (float64, error) {
	today := time.Now().In(wib).Format(time.DateOnly)
	var r float64
	if err := a.db.QueryRowContext(ctx, `SELECT idr FROM fx_rates WHERE date = ? AND currency = 'XAU'`, today).Scan(&r); err == nil {
		return r, nil
	}
	usd, err := a.idrRate(ctx, "USD", today)
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", a.cfg.goldURL+"/price/XAU", nil)
	if err != nil {
		return 0, fmt.Errorf("gold request: %w", err)
	}
	req.Header.Set("User-Agent", "kantong")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("gold fetch: %w", err)
	}
	defer res.Body.Close()
	var body struct {
		Price float64 `json:"price"` // USD per troy ounce
	}
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&body) != nil || body.Price <= 0 {
		return 0, fmt.Errorf("gold fetch: HTTP %d", res.StatusCode)
	}
	r = body.Price / 31.1034768 * usd
	a.db.ExecContext(ctx, `INSERT OR REPLACE INTO fx_rates (date, currency, idr) VALUES (?, 'XAU', ?)`, today, r)
	return r, nil
}
