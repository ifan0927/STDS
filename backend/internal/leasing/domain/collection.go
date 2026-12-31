package domain

func CollectionState(today, due Date, amountDue, received, outstanding int, settled bool) (string, int) {
	days := int((today.midnightUTC().Unix() - due.midnightUTC().Unix()) / 86400)
	switch {
	case amountDue == 0:
		return "waived", 0
	case settled:
		return "settled", 0
	case outstanding == 0:
		return "paid", 0
	case days > 0:
		return "overdue", days
	case received > 0:
		return "partial", 0
	case days == 0:
		return "due_today", 0
	default:
		return "upcoming", 0
	}
}
