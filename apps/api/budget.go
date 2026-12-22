package main

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"
)

// ---------- budgets ----------

type BudgetLine struct {
	Category string `json:"category"`
	Limit    *int64 `json:"limit"`
	Spent    int64  `json:"spent"`
	InBudget bool   `json:"in_budget"`
}

type Upcoming struct {
	RecurringID int64  `json:"recurring_id"`
	Date        string `json:"date"`
	Merchant    string `json:"merchant"`
	Category    string `json:"category"`
	Type        string `json:"type"`
	Amount      int64  `json:"amount"` // IDR, estimated at today's rate for foreign amounts
	Auto        bool   `json:"auto"`
}

func today() string { return time.Now().In(wib).Format(time.DateOnly) }

// budget returns limits vs spending for one month, plus bills still to come in it.
func (a *app) budget(w http.ResponseWriter, r *http.Request) {
	from, to, err := monthRange(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	lines := map[string]*BudgetLine{}
	var order []string
	line := func(cat string) *BudgetLine {
		if l := lines[cat]; l != nil {
			return l
		}
		l := &BudgetLine{Category: cat, InBudget: true}
		lines[cat] = l
		order = append(order, cat)
		return l
	}

	// effective limit = latest row at or before this month
	uid := userID(r)
	rows, err := a.db.Query(`SELECT b.category, b.amount FROM budgets b
		WHERE b.user_id = ?1 AND b.month = (SELECT MAX(month) FROM budgets WHERE user_id = ?1 AND category = b.category AND month <= ?2) AND b.amount > 0
		ORDER BY b.amount DESC`, uid, from)
	if err != nil {
		a.fail(w, err)
		return
	}
	var overall *int64
	for rows.Next() {
		var cat string
		var amt int64
		if err := rows.Scan(&cat, &amt); err != nil {
			rows.Close()
			a.fail(w, err)
			return
		}
		if cat == "" {
			overall = &amt
		} else {
			line(cat).Limit = &amt
		}
	}
	rows.Close()

	rows, err = a.db.Query(`SELECT t.category, SUM(t.amount), MAX(c.in_budget) FROM (SELECT * FROM transactions WHERE `+txScope+`) t
		JOIN categories c ON c.user_id = t.user_id AND c.name = t.category AND c.type = t.type
		WHERE t.type = 'out' AND t.occurred_at >= @from AND t.occurred_at < @to
		GROUP BY t.category ORDER BY SUM(t.amount) DESC`, sql.Named("uid", uid), sql.Named("from", from), sql.Named("to", to))
	if err != nil {
		a.fail(w, err)
		return
	}
	var spent int64
	for rows.Next() {
		var cat string
		var sum int64
		var in bool
		if err := rows.Scan(&cat, &sum, &in); err != nil {
			rows.Close()
			a.fail(w, err)
			return
		}
		l := line(cat)
		l.Spent, l.InBudget = sum, in
		if in {
			spent += sum
		}
	}
	rows.Close()

	// excluded categories that only have a limit still need their flag
	for _, l := range lines {
		if l.Spent == 0 {
			a.db.QueryRow(`SELECT in_budget FROM categories WHERE user_id = ? AND type = 'out' AND name = ?`, uid, l.Category).Scan(&l.InBudget)
		}
	}

	upcoming, err := a.upcoming(r.Context(), uid, from, to)
	if err != nil {
		a.fail(w, err)
		return
	}
	var upTotal int64
	for _, u := range upcoming {
		if u.Type == "out" {
			upTotal += u.Amount
		}
	}

	daysLeft := 0
	if now := time.Now().In(wib); now.Format("2006-01") == from {
		end, _ := time.ParseInLocation("2006-01", to, wib)
		daysLeft = int(end.Sub(now).Hours()/24) + 1
	}
	out := make([]BudgetLine, 0, len(order))
	for _, c := range order {
		out = append(out, *lines[c])
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"month": from, "overall": overall, "spent": spent, "upcoming_total": upTotal,
		"days_left": daysLeft, "categories": out, "upcoming": upcoming,
	})
}

// setBudget body: {"month":"2026-11","category":"" (overall) | "<out category>","amount":3000000}; 0 removes it.
func (a *app) setBudget(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Month    string `json:"month"`
		Category string `json:"category"`
		Amount   int64  `json:"amount"`
	}
	if !decode(w, r, &b) {
		return
	}
	if _, err := time.Parse("2006-01", b.Month); err != nil {
		writeErr(w, http.StatusBadRequest, "month must be YYYY-MM")
		return
	}
	if b.Amount < 0 {
		writeErr(w, http.StatusBadRequest, "amount must be >= 0")
		return
	}
	uid := userID(r)
	if b.Category != "" && !a.categoryExists(uid, b.Category, "out") {
		writeErr(w, http.StatusBadRequest, "unknown expense category")
		return
	}
	if _, err := a.db.Exec(`INSERT OR REPLACE INTO budgets (user_id, month, category, amount) VALUES (?, ?, ?, ?)`, uid, b.Month, b.Category, b.Amount); err != nil {
		a.fail(w, err)
		return
	}
	a.hub.publish(uid, "budget.changed", map[string]any{})
	w.WriteHeader(http.StatusNoContent)
}

type alert struct{ Title, Body string }

// budgetAlerts lists the notifications for t taking this month's spending past 80% or 100% of its
// category's limit or of the overall one. Comparing before and after t means each crossing alerts once,
// with nothing stored. Back-dated spending in past months stays quiet.
func (a *app) budgetAlerts(uid int64, t Tx) []alert {
	if t.Type != "out" || t.Amount <= 0 || len(t.OccurredAt) < 7 || t.OccurredAt[:7] != time.Now().In(wib).Format("2006-01") {
		return nil
	}
	from, _ := time.Parse("2006-01", t.OccurredAt[:7])
	args := []any{sql.Named("uid", uid), sql.Named("from", from.Format("2006-01")), sql.Named("to", from.AddDate(0, 1, 0).Format("2006-01")), sql.Named("cat", t.Category)}
	var out []alert
	check := func(name, filter string) {
		var limit int64
		a.db.QueryRow(`SELECT amount FROM budgets WHERE user_id = ? AND category = ? AND month <= ? ORDER BY month DESC LIMIT 1`,
			uid, name, from.Format("2006-01")).Scan(&limit)
		if limit <= 0 {
			return
		}
		var after int64
		if err := a.db.QueryRow(`SELECT COALESCE(SUM(t.amount), 0) FROM (SELECT * FROM transactions WHERE `+txScope+`) t
			JOIN categories c ON c.user_id = t.user_id AND c.name = t.category AND c.type = t.type
			WHERE t.type = 'out' AND t.occurred_at >= @from AND t.occurred_at < @to AND `+filter, args...).Scan(&after); err != nil {
			return
		}
		before := after - t.Amount
		label := "Budget " + name
		if name == "" {
			label = "Budget bulan ini"
		}
		switch {
		case before < limit && after >= limit:
			out = append(out, alert{label + " terlampaui", fmt.Sprintf("Terpakai %s dari %s, lebih %s.", rupiah(after), rupiah(limit), rupiah(after-limit))})
		case before*5 < limit*4 && after*5 >= limit*4:
			out = append(out, alert{fmt.Sprintf("%s sudah %d%%", label, after*100/limit), fmt.Sprintf("Terpakai %s dari %s, sisa %s.", rupiah(after), rupiah(limit), rupiah(limit-after))})
		}
	}
	check(t.Category, "t.category = @cat")
	var in bool
	a.db.QueryRow(`SELECT in_budget FROM categories WHERE user_id = @uid AND type = 'out' AND name = @cat`, args...).Scan(&in)
	if in {
		check("", "c.in_budget = 1")
	}
	return out
}

// ---------- recurring ----------

type Recurring struct {
	ID         int64    `json:"id"`
	Type       string   `json:"type"`
	Category   string   `json:"category"`
	Merchant   string   `json:"merchant"`
	Account    string   `json:"account"`
	ToAccount  string   `json:"to_account"` // transfers only: own destination account
	Note       string   `json:"note"`
	Amount     int64    `json:"amount"`
	Currency   string   `json:"currency"`
	OrigAmount *float64 `json:"orig_amount"`
	Freq       string   `json:"freq"`
	NextDate   string   `json:"next_date"`
	Auto       bool     `json:"auto"`
	Mask       int      `json:"mask"` // weekly: bit 0 = Sunday … 6 = Saturday; monthly: bit 0 = Jan … 11 = Dec; 0 = every period
	day        int
	uid        int64 // owner, so the background poster books occurrences to the right account
}

const recCols = `user_id, id, type, category, merchant, account, to_account, note, amount, currency, orig_amount, freq, next_date, auto, day, mask`

func scanRec(s scanner) (Recurring, error) {
	var x Recurring
	err := s.Scan(&x.uid, &x.ID, &x.Type, &x.Category, &x.Merchant, &x.Account, &x.ToAccount, &x.Note, &x.Amount, &x.Currency, &x.OrigAmount,
		&x.Freq, &x.NextDate, &x.Auto, &x.day, &x.Mask)
	return x, err
}

// nextDate steps one period, keeping the anchor day (31 -> last day of shorter months).
func nextDate(t time.Time, freq string, day int) time.Time {
	y, m := t.Year(), t.Month()
	switch freq {
	case "weekly":
		return t.AddDate(0, 0, 7)
	case "yearly":
		y++
	default:
		m++
	}
	last := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
	return time.Date(y, m, min(day, last), 0, 0, 0, 0, time.UTC)
}

// on reports whether t is one of x's selected weekdays/months (always true without a mask).
func (x Recurring) on(t time.Time) bool {
	switch {
	case x.Mask == 0:
		return true
	case x.Freq == "weekly":
		return x.Mask&(1<<t.Weekday()) != 0
	default: // monthly
		return x.Mask&(1<<(t.Month()-1)) != 0
	}
}

// next is the occurrence after date: one period on, then onward to a selected weekday/month.
func (x Recurring) next(date string) (string, error) {
	t, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return "", fmt.Errorf("recurring %d: bad date %q", x.ID, date)
	}
	if x.Mask != 0 && x.Freq == "weekly" { // day by day
		for t = t.AddDate(0, 0, 1); !x.on(t); t = t.AddDate(0, 0, 1) {
		}
		return t.Format(time.DateOnly), nil
	}
	for t = nextDate(t, x.Freq, x.day); !x.on(t); t = nextDate(t, x.Freq, x.day) {
	}
	return t.Format(time.DateOnly), nil
}

// tx builds the transaction for one occurrence; Amount 0 + foreign currency converts at that date's rate.
func (x Recurring) tx(date string) Tx {
	ref := fmt.Sprintf("recurring:%d:%s", x.ID, date)
	return Tx{OccurredAt: date + "T09:00:00+07:00", Amount: x.Amount, Type: x.Type, Category: x.Category,
		Merchant: x.Merchant, Account: x.Account, ToAccount: x.ToAccount, Note: x.Note, Source: "manual", SourceRef: &ref,
		Currency: x.Currency, OrigAmount: x.OrigAmount}
}

// recurrings lists recurring items matching where (which must filter user_id unless the caller
// serves every account, like postDue).
func (a *app) recurrings(ctx context.Context, where string, args ...any) ([]Recurring, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT `+recCols+` FROM recurring `+where+` ORDER BY next_date, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Recurring{}
	for rows.Next() {
		x, err := scanRec(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// upcoming lists occurrences not yet posted in [from, to) months; for the current month overdue ones are included.
func (a *app) upcoming(ctx context.Context, uid int64, from, to string) ([]Upcoming, error) {
	recs, err := a.recurrings(ctx, "WHERE user_id = ?", uid)
	if err != nil {
		return nil, err
	}
	start := from + "-01"
	if from == time.Now().In(wib).Format("2006-01") {
		start = "0000-00-00"
	}
	end := to + "-01"
	out := []Upcoming{}
	for _, x := range recs {
		amt := x.Amount
		if amt == 0 && x.OrigAmount != nil {
			if rate, err := a.idrRate(ctx, x.Currency, ""); err == nil {
				amt = int64(math.Round(*x.OrigAmount * rate))
			}
		}
		for d := x.NextDate; d < end; d, err = x.next(d) {
			if err != nil {
				return nil, err
			}
			if d >= start {
				out = append(out, Upcoming{x.ID, d, x.Merchant, x.Category, x.Type, amt, x.Auto})
			}
		}
	}
	slices.SortStableFunc(out, func(x, y Upcoming) int { return strings.Compare(x.Date, y.Date) })
	return out, nil
}

func (a *app) listRecurring(w http.ResponseWriter, r *http.Request) {
	recs, err := a.recurrings(r.Context(), "WHERE user_id = ?", userID(r))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, recs)
}

// checkRec validates x by building its first occurrence as a transaction.
func (a *app) checkRec(w http.ResponseWriter, r *http.Request, x *Recurring) bool {
	limit := map[string]int{"weekly": 1<<7 - 1, "monthly": 1<<12 - 1, "yearly": 0}
	if max, ok := limit[x.Freq]; !ok || x.Mask < 0 || x.Mask > max {
		writeErr(w, http.StatusBadRequest, "freq must be weekly, monthly or yearly; mask selects weekdays (weekly, 7 bits) or months (monthly, 12 bits)")
		return false
	}
	start, err := time.Parse(time.DateOnly, x.NextDate)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "next_date must be YYYY-MM-DD")
		return false
	}
	t := x.tx(x.NextDate)
	x.uid = userID(r)
	if !a.validateTx(w, r, x.uid, &t) {
		return false
	}
	x.Merchant, x.Account, x.ToAccount, x.Note, x.Currency, x.OrigAmount = t.Merchant, t.Account, t.ToAccount, t.Note, t.Currency, t.OrigAmount
	if x.Currency == "IDR" {
		x.Amount = t.Amount
	}
	x.day = start.Day()
	if !x.on(start) { // e.g. a Saturday start for a Mon–Fri item moves to Monday
		x.NextDate, _ = x.next(x.NextDate) // parsed above, can't fail
	}
	return true
}

func (a *app) createRecurring(w http.ResponseWriter, r *http.Request) {
	var x Recurring
	if !decode(w, r, &x) || !a.checkRec(w, r, &x) {
		return
	}
	res, err := a.db.Exec(`INSERT INTO recurring (user_id, type, category, merchant, account, to_account, note, amount, currency, orig_amount, freq, day, next_date, auto, mask)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, x.uid, x.Type, x.Category, x.Merchant, x.Account, x.ToAccount, x.Note, x.Amount, x.Currency,
		x.OrigAmount, x.Freq, x.day, x.NextDate, x.Auto, x.Mask)
	if err != nil {
		a.fail(w, err)
		return
	}
	x.ID, _ = res.LastInsertId()
	a.postDue(r.Context()) // an auto item dated today or earlier posts right away
	a.hub.publish(x.uid, "budget.changed", map[string]any{})
	writeJSON(w, http.StatusCreated, x)
}

func (a *app) getRec(w http.ResponseWriter, r *http.Request) (Recurring, bool) {
	id, ok := pathID(w, r)
	if !ok {
		return Recurring{}, false
	}
	x, err := scanRec(a.db.QueryRow(`SELECT `+recCols+` FROM recurring WHERE id = ? AND user_id = ?`, id, userID(r)))
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "not found")
		return x, false
	} else if err != nil {
		a.fail(w, err)
		return x, false
	}
	return x, true
}

func (a *app) patchRecurring(w http.ResponseWriter, r *http.Request) {
	x, ok := a.getRec(w, r)
	if !ok || !decode(w, r, &x) || !a.checkRec(w, r, &x) {
		return
	}
	_, err := a.db.Exec(`UPDATE recurring SET type = ?, category = ?, merchant = ?, account = ?, to_account = ?, note = ?, amount = ?, currency = ?,
		orig_amount = ?, freq = ?, day = ?, next_date = ?, auto = ?, mask = ? WHERE id = ? AND user_id = ?`, x.Type, x.Category, x.Merchant, x.Account, x.ToAccount, x.Note,
		x.Amount, x.Currency, x.OrigAmount, x.Freq, x.day, x.NextDate, x.Auto, x.Mask, x.ID, x.uid)
	if err != nil {
		a.fail(w, err)
		return
	}
	a.postDue(r.Context())
	a.hub.publish(x.uid, "budget.changed", map[string]any{})
	writeJSON(w, http.StatusOK, x)
}

func (a *app) deleteRecurring(w http.ResponseWriter, r *http.Request) {
	x, ok := a.getRec(w, r)
	if !ok {
		return
	}
	if _, err := a.db.Exec(`DELETE FROM recurring WHERE id = ? AND user_id = ?`, x.ID, x.uid); err != nil {
		a.fail(w, err)
		return
	}
	a.hub.publish(x.uid, "budget.changed", map[string]any{})
	w.WriteHeader(http.StatusNoContent)
}

// advanceRecurring handles the next occurrence: records it (default) or skips it with ?skip=1.
func (a *app) advanceRecurring(w http.ResponseWriter, r *http.Request) {
	x, ok := a.getRec(w, r)
	if !ok {
		return
	}
	if r.URL.Query().Get("skip") == "" {
		if err := a.postOccurrence(r.Context(), x); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	next, err := x.next(x.NextDate)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := a.db.Exec(`UPDATE recurring SET next_date = ? WHERE id = ? AND user_id = ?`, next, x.ID, x.uid); err != nil {
		a.fail(w, err)
		return
	}
	a.hub.publish(x.uid, "budget.changed", map[string]any{})
	w.WriteHeader(http.StatusNoContent)
}

// postOccurrence records x's next occurrence; already-recorded occurrences are ignored.
func (a *app) postOccurrence(ctx context.Context, x Recurring) error {
	t := x.tx(x.NextDate)
	if body := a.checkTx(ctx, x.uid, &t); body != nil {
		return fmt.Errorf("%v", body["error"])
	}
	if err := a.insertTx(x.uid, &t); err != nil && !strings.Contains(err.Error(), "UNIQUE") {
		return err
	}
	return nil
}

// postDue records every auto occurrence dated today or earlier, for every account.
func (a *app) postDue(ctx context.Context) {
	recs, err := a.recurrings(ctx, `WHERE auto = 1 AND next_date <= ?`, today())
	if err != nil {
		slog.Error("recurring", "err", err)
		return
	}
	for _, x := range recs {
		for x.NextDate <= today() {
			if err := a.postOccurrence(ctx, x); err != nil {
				slog.Error("recurring post", "id", x.ID, "err", err) // retried next hour
				break
			}
			if x.NextDate, err = x.next(x.NextDate); err != nil {
				slog.Error("recurring advance", "err", err)
				break
			}
			if _, err := a.db.ExecContext(ctx, `UPDATE recurring SET next_date = ? WHERE id = ?`, x.NextDate, x.ID); err != nil {
				slog.Error("recurring advance", "id", x.ID, "err", err)
				break
			}
		}
	}
}

// ---------- export ----------

// exportFilter picks what the export writes. q searches the text columns (no 200 cap
// here); from/to (YYYY-MM-DD, inclusive, WIB) bound the dates; category and account may repeat.
// The older month=YYYY-MM still works when there is no q and no from/to; with none
// of these everything is exported. file is the download name.
func exportFilter(r *http.Request) (where string, args []any, file string, err error) {
	v := r.URL.Query()
	where, args, file = txScope, []any{sql.Named("uid", userID(r))}, "kantong"
	q := strings.TrimSpace(v.Get("q"))
	if q != "" {
		where += ` AND ` + txSearch
		args = append(args, likeArg(q))
		file += "-cari-" + slug(q)
	}
	from, to := v.Get("from"), v.Get("to")
	for _, d := range []string{from, to} {
		if _, err := time.Parse(time.DateOnly, d); d != "" && err != nil {
			return "", nil, "", errors.New("from and to must be YYYY-MM-DD")
		}
	}
	switch {
	case from != "" && to != "" && from > to:
		return "", nil, "", errors.New("from is after to")
	case from != "" || to != "":
		if from != "" {
			where += ` AND occurred_at >= @from`
			args = append(args, sql.Named("from", from))
		}
		if to != "" { // occurred_at is RFC3339 in +07:00, so the next day's date is a strict upper bound
			t, _ := time.Parse(time.DateOnly, to)
			where += ` AND occurred_at < @to`
			args = append(args, sql.Named("to", t.AddDate(0, 0, 1).Format(time.DateOnly)))
		}
		file += "-" + cmp.Or(from, "awal") + "_" + cmp.Or(to, "akhir")
	case q == "" && v.Get("month") != "":
		from, to, err := monthRange(r)
		if err != nil {
			return "", nil, "", err
		}
		where += ` AND occurred_at >= @from AND occurred_at < @to`
		args = append(args, sql.Named("from", from), sql.Named("to", to))
		file += "-" + from
	case q == "":
		file += "-semua-" + today()
	}
	var cats []string
	for _, c := range v["category"] {
		if c != "" && !slices.Contains(cats, c) {
			cats = append(cats, c)
		}
	}
	if len(cats) > 0 {
		ph := make([]string, len(cats))
		names := make([]string, len(cats))
		for i, c := range cats {
			ph[i] = fmt.Sprintf("@cat%d", i)
			args = append(args, sql.Named(fmt.Sprintf("cat%d", i), c))
			names[i] = slug(c)
		}
		where += ` AND category IN (` + strings.Join(ph, ", ") + `)`
		if part := strings.Join(names, "+"); len(cats) <= 3 && len(part) <= 40 {
			file += "-" + part
		} else {
			file += fmt.Sprintf("-%d-kategori", len(cats))
		}
	}
	// account may repeat too; a transaction matches when it leaves or (as a transfer) lands in one of them
	var accts []string
	for _, a := range v["account"] {
		if a = strings.ToLower(strings.TrimSpace(a)); a != "" && !slices.Contains(accts, a) {
			accts = append(accts, a)
		}
	}
	if len(accts) > 0 {
		ph := make([]string, len(accts))
		names := make([]string, len(accts))
		for i, a := range accts {
			ph[i] = fmt.Sprintf("@acct%d", i)
			args = append(args, sql.Named(fmt.Sprintf("acct%d", i), a))
			names[i] = slug(a)
		}
		in := ` IN (` + strings.Join(ph, ", ") + `)`
		where += ` AND (lower(trim(account))` + in + ` OR lower(trim(to_account))` + in + `)`
		if part := strings.Join(names, "+"); len(accts) <= 3 && len(part) <= 40 {
			file += "-" + part
		} else {
			file += fmt.Sprintf("-%d-aset", len(accts))
		}
	}
	return where, args, strings.TrimSuffix(file, "-") + ".xlsx", nil
}

// slug keeps ASCII letters and digits, lowercased (safe in a header); every other run becomes one "-"
func slug(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(c rune) bool { return (c < 'a' || c > 'z') && (c < '0' || c > '9') }), "-")
}

// exportSummary previews what export.xlsx would write, for the export sheet
func (a *app) exportSummary(w http.ResponseWriter, r *http.Request) {
	where, args, file, err := exportFilter(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var p struct {
		Count int64  `json:"count"`
		First string `json:"first"`
		Last  string `json:"last"`
		In    int64  `json:"in"`
		Out   int64  `json:"out"`
		File  string `json:"file"`
	}
	p.File = file
	if err := a.db.QueryRow(`SELECT COUNT(*), COALESCE(MIN(occurred_at), ''), COALESCE(MAX(occurred_at), ''),
		COALESCE(SUM(CASE WHEN type = 'in' THEN amount END), 0), COALESCE(SUM(CASE WHEN type = 'out' THEN amount END), 0)
		FROM transactions WHERE `+where, args...).
		Scan(&p.Count, &p.First, &p.Last, &p.In, &p.Out); err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *app) exportXLSX(w http.ResponseWriter, r *http.Request) {
	where, args, file, err := exportFilter(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	rows, err := a.db.Query(`SELECT `+txCols+` FROM transactions WHERE `+where+` ORDER BY occurred_at, id`, args...)
	if err != nil {
		a.fail(w, err)
		return
	}
	defer rows.Close()
	var out [][]any
	for rows.Next() {
		t, err := scanTx(rows)
		if err != nil {
			a.fail(w, err)
			return
		}
		var orig any
		if t.OrigAmount != nil {
			orig = *t.OrigAmount
		}
		when := t.OccurredAt
		if tm, err := time.Parse(time.RFC3339, t.OccurredAt); err == nil {
			when = tm.In(wib).Format("2006-01-02 15:04")
		}
		src := t.Source
		if t.SourceRef != nil && strings.HasPrefix(*t.SourceRef, "recurring:") {
			src += " recurring" // posted by postRecurring
		}
		out = append(out, []any{when, t.Type, t.Category, t.Merchant, t.Account, t.Amount, t.Currency, orig, t.Note, src})
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+file+`"`)
	if err := writeXLSX(w, []string{"Tanggal", "Tipe", "Kategori", "Merchant", "Akun", "Jumlah (IDR)", "Mata uang", "Jumlah asli", "Catatan", "Sumber"}, out); err != nil {
		slog.Error("export", "err", err)
	}
}
