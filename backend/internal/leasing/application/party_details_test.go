package application

import (
	"encoding/json"
	"testing"
)

func TestLEASE_028_IdempotencyInputWithoutDetails(t *testing.T) {
	// The platform hashes this exact JSON after identity preparation.
	in := NewParty{Category: "person", Name: "測試", Phones: []string{"000"}}
	check := func(want string) {
		t.Helper()
		got, err := json.Marshal(in)
		if err != nil || string(got) != want {
			t.Errorf("idempotency input = %s, %v, want %s", got, err, want)
		}
	}
	check(`{"Category":"person","Name":"測試","Phones":["000"]}`)
	in.IdentityType, in.IdentityLookup = "passport", []byte{1, 2, 3}
	check(`{"Category":"person","Name":"測試","Phones":["000"],"IdentityType":"passport","IdentityNumber":"AQID"}`)
}
