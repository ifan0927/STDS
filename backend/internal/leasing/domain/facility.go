package domain

import (
	"slices"
	"strings"
	"unicode/utf8"

	platform "stds/backend/internal/platform/domain"
)

const FacilityNameMaxLength = 20

var (
	ErrFacilityNotFound     = platform.Define("leasing.facility_not_found", platform.KindNotFound, "找不到設施項目")
	ErrFacilityState        = platform.Define("leasing.facility_state", platform.KindConflict, "設施項目目前的狀態不允許此操作")
	ErrFacilityNameRequired = platform.Define("leasing.facility_name_required", platform.KindInvalid, "請輸入設施名稱")
	ErrFacilityNameInvalid  = platform.Define("leasing.facility_name_invalid", platform.KindInvalid, "設施名稱含有無法使用的字元")
	ErrFacilityNameTooLong  = platform.Define("leasing.facility_name_too_long", platform.KindInvalid, "設施名稱最多 20 個字")
	ErrFacilityNameTaken    = platform.Define("leasing.facility_name_taken", platform.KindConflict, "此清單已有同名的設施")
)

type Category string
type Status string

const (
	Room   Category = "room"
	Public Category = "public"

	Active   Status = "active"
	Inactive Status = "inactive"
)

var facilityTransitions = map[Status][]Status{
	Active:   {Inactive},
	Inactive: {Active},
}

type FacilityCommand int

const (
	Rename FacilityCommand = iota
	Deactivate
	Restore
)

// Next also decides which commands to offer for the current status.
func (cmd FacilityCommand) Next(current Status) (Status, bool) {
	switch cmd {
	case Rename:
		return current, current == Active
	case Deactivate:
		return Inactive, slices.Contains(facilityTransitions[current], Inactive)
	case Restore:
		return Active, slices.Contains(facilityTransitions[current], Active)
	}
	return current, false
}

// Known reports whether the stored values describe a facility.
func Known(category Category, status Status) bool {
	_, ok := facilityTransitions[status]
	return (category == Room || category == Public) && ok
}

// ValidateNewFacility returns the trimmed spelling. The database enforces
// case-insensitive uniqueness within the category, including concurrent writes.
func ValidateNewFacility(category Category, name string) (string, error) {
	if category != Room && category != Public {
		return "", platform.AtField(platform.ErrInvalidRequest, "category")
	}
	name = strings.Trim(name, " \u3000")
	switch {
	case name == "":
		return "", platform.AtField(ErrFacilityNameRequired, "name")
	case strings.ContainsRune(name, '\x00'):
		return "", platform.AtField(ErrFacilityNameInvalid, "name")
	case utf8.RuneCountInString(name) > FacilityNameMaxLength:
		return "", platform.AtField(ErrFacilityNameTooLong, "name")
	}
	return name, nil
}
