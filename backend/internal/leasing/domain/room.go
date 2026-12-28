package domain

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	platform "stds/backend/internal/platform/domain"
)

const (
	RoomNumberMaxLength = 20
	RoomFloorMaxLength  = 10
	RoomNoteMaxLength   = 2000
)

var (
	ErrRoomNotFound        = platform.Define("leasing.room_not_found", platform.KindNotFound, "找不到此房間")
	ErrRoomState           = platform.Define("leasing.room_state", platform.KindConflict, "房間目前的狀態不允許此操作")
	ErrRoomInUse           = platform.Define("leasing.room_in_use", platform.KindConflict, "此房間有租約，不能刪除")
	ErrRoomLeased          = platform.Define("leasing.room_leased", platform.KindConflict, "此房間有租約，不能停用")
	ErrRoomNumberRequired  = platform.Define("leasing.room_number_required", platform.KindInvalid, "請輸入房號")
	ErrRoomNumberInvalid   = platform.Define("leasing.room_number_invalid", platform.KindInvalid, "房號含有無法使用的字元")
	ErrRoomNumberTooLong   = platform.Define("leasing.room_number_too_long", platform.KindInvalid, "房號最多 20 個字")
	ErrRoomNumberTaken     = platform.Define("leasing.room_number_taken", platform.KindConflict, "這個物業已有相同的房號")
	ErrRoomPropertyUnknown = platform.Define("leasing.room_property_unknown", platform.KindInvalid, "找不到這個物業，請重新選擇")
	ErrRoomPropertyEnded   = platform.Define("leasing.room_property_ended", platform.KindConflict, "此物業已結束代管，不能新增房間")
	ErrRoomFloorInvalid    = platform.Define("leasing.room_floor_invalid", platform.KindInvalid, "樓層含有無法使用的字元")
	ErrRoomFloorTooLong    = platform.Define("leasing.room_floor_too_long", platform.KindInvalid, "樓層最多 10 個字")
	ErrRoomAreaNotPositive = platform.Define("leasing.room_area_not_positive", platform.KindInvalid, "坪數要大於 0")
	ErrRoomNoteInvalid     = platform.Define("leasing.room_note_invalid", platform.KindInvalid, "備註含有無法使用的字元")
	ErrRoomNoteTooLong     = platform.Define("leasing.room_note_too_long", platform.KindInvalid, "備註最多 2,000 個字")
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

func ValidateRoomFloor(raw string) (string, *platform.Error) {
	floor := strings.Trim(raw, " \u3000")
	switch {
	case strings.ContainsRune(floor, '\x00'):
		return "", platform.AtField(ErrRoomFloorInvalid, "floor")
	case utf8.RuneCountInString(floor) > RoomFloorMaxLength:
		return "", platform.AtField(ErrRoomFloorTooLong, "floor")
	}
	return floor, nil
}

func ValidateRoomAreaHundredths(area int) *platform.Error {
	if area <= 0 {
		return platform.AtField(ErrRoomAreaNotPositive, "areaHundredths")
	}
	return nil
}

func ValidateRoomNote(raw string) (string, *platform.Error) {
	switch {
	case strings.TrimSpace(raw) == "":
		return "", nil
	case strings.ContainsRune(raw, '\x00'):
		return "", platform.AtField(ErrRoomNoteInvalid, "note")
	case utf8.RuneCountInString(raw) > RoomNoteMaxLength:
		return "", platform.AtField(ErrRoomNoteTooLong, "note")
	}
	return raw, nil
}

type RoomStatus string

const (
	Rentable     RoomStatus = "rentable"
	RoomInactive RoomStatus = "inactive"
)

var roomTransitions = map[RoomStatus][]RoomStatus{
	Rentable:     {RoomInactive},
	RoomInactive: {Rentable},
}

func (s RoomStatus) Known() bool {
	_, ok := roomTransitions[s]
	return ok
}

func (s RoomStatus) CanTransitionTo(next RoomStatus) bool {
	return slices.Contains(roomTransitions[s], next)
}

func ValidateRoomTransition(next RoomStatus, canTransition, hasLeases bool) *platform.Error {
	if !canTransition {
		return platform.New(ErrRoomState)
	}
	if next == RoomInactive && hasLeases {
		return platform.New(ErrRoomLeased)
	}
	return nil
}

func ValidateRoomDeletion(hasLeases bool) *platform.Error {
	if hasLeases {
		return platform.New(ErrRoomInUse)
	}
	return nil
}

type RentCycle string

const (
	Annual     RentCycle = "annual"
	Semiannual RentCycle = "semiannual"
	Quarterly  RentCycle = "quarterly"
	Monthly    RentCycle = "monthly"
)

func (c RentCycle) Known() bool {
	return c.maxHalfMonths() > 0
}

func (c RentCycle) maxHalfMonths() int {
	switch c {
	case Annual:
		return 24
	case Semiannual:
		return 12
	case Quarterly:
		return 6
	case Monthly:
		return 2
	}
	return 0
}

var (
	ErrRoomRentsRequired         = platform.Define("leasing.room_rents_required", platform.KindInvalid, "至少填一種繳法")
	ErrRoomRentCycleRepeated     = platform.Define("leasing.room_rent_cycle_repeated", platform.KindInvalid, "同一種繳法只能填一次")
	ErrRoomRentAmountNotPositive = platform.Define("leasing.room_rent_amount_not_positive", platform.KindInvalid, "月租金要大於 0")
	ErrRoomRentMonthsOutOfRange  = platform.Define("leasing.room_rent_months_out_of_range", platform.KindInvalid, "計費月數不能超過這種繳法的月數")
	ErrRoomRentDueNotWhole       = platform.Define("leasing.room_rent_due_not_whole", platform.KindInvalid, "每期應繳必須是整數元，請調整月租金或計費月數")
)

type RoomRent struct {
	Cycle                          RentCycle
	MonthlyRent, BillingHalfMonths int
}

func ValidateRoomRents(rents []RoomRent) error {
	if len(rents) == 0 {
		return platform.AtField(ErrRoomRentsRequired, "rents")
	}
	var errs platform.Errors
	seen := make(map[RentCycle]bool)
	for i, rent := range rents {
		field := "rents[" + strconv.Itoa(i) + "]"
		max := rent.Cycle.maxHalfMonths()
		if max == 0 {
			errs = append(errs, platform.AtField(platform.ErrInvalidRequest, field+".cycle"))
		} else if seen[rent.Cycle] {
			errs = append(errs, platform.AtField(ErrRoomRentCycleRepeated, field+".cycle"))
		}
		seen[rent.Cycle] = true
		if rent.MonthlyRent <= 0 {
			errs = append(errs, platform.AtField(ErrRoomRentAmountNotPositive, field+".monthlyRent"))
		}
		months := field + ".billingHalfMonths"
		if rent.BillingHalfMonths <= 0 || (max > 0 && rent.BillingHalfMonths > max) {
			errs = append(errs, platform.AtField(ErrRoomRentMonthsOutOfRange, months))
		} else if max > 0 && rent.MonthlyRent > 0 {
			if _, err := AmountDue(rent.MonthlyRent, rent.BillingHalfMonths); err != nil {
				errs = append(errs, platform.AtField(ErrRoomRentDueNotWhole, months))
			}
		}
	}
	return errs.OrNil()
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
