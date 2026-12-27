package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	platform "stds/backend/internal/platform/domain"
)

var (
	ErrPartyBirthDateInFuture        = platform.Define("leasing.party_birth_date_in_future", platform.KindInvalid, "生日不可晚於今天")
	ErrPartyRegisteredAddressTooLong = platform.Define("leasing.party_registered_address_too_long", platform.KindInvalid, "戶籍地址最多 100 個字")
	ErrPartyOccupationTooLong        = platform.Define("leasing.party_occupation_too_long", platform.KindInvalid, "職業最多 50 個字")
	ErrPartyEmergencyContactTooLong  = platform.Define("leasing.party_emergency_contact_too_long", platform.KindInvalid, "緊急聯絡人最多 100 個字")
	ErrPartyPersonOnly               = platform.Define("leasing.party_person_only", platform.KindInvalid, "只有個人客戶可以填寫此欄位")

	// The domain cannot load zone files. Taiwan uses UTC+8 for today's date.
	taipei = time.FixedZone("Asia/Taipei", 8*60*60)
)

type PartyDetails struct {
	BirthDate         *Date
	RegisteredAddress string
	Occupation        string
	EmergencyContact  string
}

func ValidatePartyDetails(category PartyCategory, in PartyDetails, now time.Time) (PartyDetails, error) {
	var errs platform.Errors
	if birth := in.BirthDate; birth != nil {
		today := dateFromTime(now.In(taipei))
		switch {
		case category == Company:
			errs = append(errs, platform.AtField(ErrPartyPersonOnly, "birthDate"))
		case dateFromTime(birth.midnightUTC()) != *birth:
			errs = append(errs, platform.AtField(platform.ErrInvalidRequest, "birthDate"))
		case birth.midnightUTC().After(today.midnightUTC()):
			errs = append(errs, platform.AtField(ErrPartyBirthDateInFuture, "birthDate"))
		}
	}

	text := func(field, raw string, personOnly bool, limit int, tooLong platform.Code) string {
		value := strings.Trim(raw, " \u3000")
		switch {
		case strings.ContainsRune(value, '\x00'):
			errs = append(errs, platform.AtField(platform.ErrInvalidRequest, field))
		case personOnly && category == Company && value != "":
			errs = append(errs, platform.AtField(ErrPartyPersonOnly, field))
		case utf8.RuneCountInString(value) > limit:
			errs = append(errs, platform.AtField(tooLong, field))
		}
		return value
	}
	in.RegisteredAddress = text("registeredAddress", in.RegisteredAddress, true, 100, ErrPartyRegisteredAddressTooLong)
	in.Occupation = text("occupation", in.Occupation, true, 50, ErrPartyOccupationTooLong)
	in.EmergencyContact = text("emergencyContact", in.EmergencyContact, false, 100, ErrPartyEmergencyContactTooLong)
	return in, errs.OrNil()
}
