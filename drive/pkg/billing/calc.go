// Package billing holds the plan, invoice and subscription lifecycle logic.
// Money is always integer cents (BRL).
package billing

import "time"

// DefaultMinChargeCents is the default minimum charge (R$ 5,00), overridable by setting.
const DefaultMinChargeCents int64 = 500

// ProrationCredit returns the value of the unused part of a paid period:
// floor(paid × remaining ÷ total), never above paidCents, 0 when the period is over or invalid.
func ProrationCredit(paidCents int64, start, end, now time.Time) int64 {
	if paidCents <= 0 || !end.After(start) || !now.Before(end) {
		return 0
	}
	from := now
	if from.Before(start) {
		from = start
	}
	total := int64(end.Sub(start) / time.Second)
	remaining := int64(end.Sub(from) / time.Second)
	if total <= 0 || remaining <= 0 {
		return 0
	}
	credit := paidCents * remaining / total
	if credit > paidCents {
		credit = paidCents
	}
	return credit
}

// ChargeAfterCredit applies a credit to a price. When the credit covers everything the
// change is free; when the remainder is below the provider minimum, the minimum is charged.
func ChargeAfterCredit(priceCents, creditCents, minCents int64) (charge int64, free bool) {
	rest := priceCents - creditCents
	if rest <= 0 {
		return 0, true
	}
	if rest < minCents {
		return minCents, false
	}
	return rest, false
}

// AddMonths adds months to t without spilling into the following month: the day is clamped
// to the last day of the target month (31 Jan + 1 month = 28/29 Feb).
func AddMonths(t time.Time, months int) time.Time {
	firstOfTarget := time.Date(t.Year(), t.Month()+time.Month(months), 1,
		t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
	lastDay := firstOfTarget.AddDate(0, 1, -1).Day()
	day := t.Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(firstOfTarget.Year(), firstOfTarget.Month(), day,
		t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}

// NextExpiry returns the expiry after buying `months` more: counted from the current expiry
// while the plan is still active, otherwise from now.
func NextExpiry(current *time.Time, now time.Time, months int) time.Time {
	base := now
	if current != nil && current.After(now) {
		base = *current
	}
	return AddMonths(base, months)
}
