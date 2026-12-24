package domain

type PartyCategory string

const (
	Person  PartyCategory = "person"
	Company PartyCategory = "company"
)

func (c PartyCategory) Known() bool {
	return c == Person || c == Company
}
