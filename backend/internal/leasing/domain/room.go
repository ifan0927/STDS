package domain

type RoomType string

const (
	Suite     RoomType = "suite"
	Shared    RoomType = "shared"
	Apartment RoomType = "apartment"
	House     RoomType = "house"
	Parking   RoomType = "parking"
)

func (t RoomType) Known() bool {
	switch t {
	case Suite, Shared, Apartment, House, Parking:
		return true
	}
	return false
}

type RoomStatus string

const (
	Rentable     RoomStatus = "rentable"
	RoomInactive RoomStatus = "inactive"
)

func (s RoomStatus) Known() bool {
	switch s {
	case Rentable, RoomInactive:
		return true
	}
	return false
}
