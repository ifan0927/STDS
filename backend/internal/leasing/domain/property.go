package domain

type PropertyStatus string

const (
	Managed PropertyStatus = "managed"
	Ended   PropertyStatus = "ended"
)

func (s PropertyStatus) Known() bool {
	return s == Managed || s == Ended
}
