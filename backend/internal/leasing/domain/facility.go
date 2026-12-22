package domain

type Category string
type Status string

const (
	Room   Category = "room"
	Public Category = "public"

	Active   Status = "active"
	Inactive Status = "inactive"
)

// Known reports whether the stored values describe a facility.
func Known(category Category, status Status) bool {
	return (category == Room || category == Public) && (status == Active || status == Inactive)
}
