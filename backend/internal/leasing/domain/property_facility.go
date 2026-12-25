package domain

import (
	"strconv"

	platform "stds/backend/internal/platform/domain"
)

var ErrPropertyFacilityUnavailable = platform.Define("leasing.property_facility_unavailable", platform.KindInvalid, "這個設施不能選用，請重新選擇")

func ValidatePropertyFacility(index int, category Category, status Status, selected bool) *platform.Error {
	if category == Public && (status == Active || (selected && status == Inactive)) {
		return nil
	}
	return platform.AtField(ErrPropertyFacilityUnavailable, "facilityIds["+strconv.Itoa(index)+"]")
}
