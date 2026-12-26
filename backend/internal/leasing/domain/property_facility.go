package domain

import (
	"strconv"

	platform "stds/backend/internal/platform/domain"
)

var (
	ErrPropertyFacilityUnavailable = platform.Define("leasing.property_facility_unavailable", platform.KindInvalid, "這個設施不能選用，請重新選擇")
	ErrRoomFacilityUnavailable     = platform.Define("leasing.room_facility_unavailable", platform.KindInvalid, "這個設備不能選用，請重新選擇")
)

func ValidatePropertyFacility(index int, category Category, status Status, selected bool) *platform.Error {
	return validateFacility(index, category, status, selected, Public, ErrPropertyFacilityUnavailable)
}

func ValidateRoomFacility(index int, category Category, status Status, selected bool) *platform.Error {
	return validateFacility(index, category, status, selected, Room, ErrRoomFacilityUnavailable)
}

func validateFacility(index int, category Category, status Status, selected bool, required Category, unavailable platform.Code) *platform.Error {
	if category == required && (status == Active || (selected && status == Inactive)) {
		return nil
	}
	return platform.AtField(unavailable, "facilityIds["+strconv.Itoa(index)+"]")
}
