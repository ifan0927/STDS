package domain

import (
	"errors"
	"strings"
	"unicode/utf8"

	platform "stds/backend/internal/platform/domain"
)

const RoomNumberMaxLength = 20

var (
	ErrRoomNotFound        = platform.Define("leasing.room_not_found", platform.KindNotFound, "找不到此房間")
	ErrRoomNumberRequired  = platform.Define("leasing.room_number_required", platform.KindInvalid, "請輸入房號")
	ErrRoomNumberInvalid   = platform.Define("leasing.room_number_invalid", platform.KindInvalid, "房號含有無法使用的字元")
	ErrRoomNumberTooLong   = platform.Define("leasing.room_number_too_long", platform.KindInvalid, "房號最多 20 個字")
	ErrRoomNumberTaken     = platform.Define("leasing.room_number_taken", platform.KindConflict, "這個物業已有相同的房號")
	ErrRoomPropertyUnknown = platform.Define("leasing.room_property_unknown", platform.KindInvalid, "找不到這個物業，請重新選擇")
	ErrRoomPropertyEnded   = platform.Define("leasing.room_property_ended", platform.KindConflict, "此物業已結束代管，不能新增房間")
)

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

func ValidateNewRoom(number string, kind RoomType) (string, error) {
	number = strings.Trim(number, " \u3000")
	switch {
	case number == "":
		return "", platform.AtField(ErrRoomNumberRequired, "number")
	case strings.ContainsRune(number, '\x00'):
		return "", platform.AtField(ErrRoomNumberInvalid, "number")
	case utf8.RuneCountInString(number) > RoomNumberMaxLength:
		return "", platform.AtField(ErrRoomNumberTooLong, "number")
	case !kind.Known():
		return "", platform.AtField(platform.ErrInvalidRequest, "type")
	}
	return number, nil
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
