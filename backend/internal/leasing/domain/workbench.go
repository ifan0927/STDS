package domain

import "time"

type LeaseStatus string

const (
	LeaseUpcoming LeaseStatus = "upcoming"
	LeaseActive   LeaseStatus = "active"
	LeaseExpired  LeaseStatus = "expired"
	LeaseVoided   LeaseStatus = "voided"
)

func TaipeiDate(now time.Time) Date {
	return dateFromTime(now.In(taipei))
}

func LeaseState(today, start, end Date) (LeaseStatus, int) {
	day := today.midnightUTC()
	days := int((end.midnightUTC().Unix() - day.Unix()) / 86400)
	switch {
	case day.Before(start.midnightUTC()):
		return LeaseUpcoming, days
	case days < 0:
		return LeaseExpired, days
	default:
		return LeaseActive, days
	}
}
