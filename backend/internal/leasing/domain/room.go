package domain

import (
	"errors"

	platform "stds/backend/internal/platform/domain"
)

var ErrRoomNotFound = platform.Define("leasing.room_not_found", platform.KindNotFound, "找不到此房間")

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

type RentCycle string

const (
	Annual     RentCycle = "annual"
	Semiannual RentCycle = "semiannual"
	Quarterly  RentCycle = "quarterly"
	Monthly    RentCycle = "monthly"
)

func (c RentCycle) Known() bool {
	switch c {
	case Annual, Semiannual, Quarterly, Monthly:
		return true
	}
	return false
}

var errAmountDueNotWhole = errors.New("leasing: amount due is not a whole number of yuan")

// AmountDue returns the amount due per period in yuan (LEASE-021): the
// monthly rent times the billing months, counted in half months. An amount
// that is not a whole number of yuan is an error, never rounded.
func AmountDue(monthlyRent, billingHalfMonths int) (int, error) {
	halves := monthlyRent * billingHalfMonths
	if halves%2 != 0 {
		return 0, errAmountDueNotWhole
	}
	return halves / 2, nil
}
