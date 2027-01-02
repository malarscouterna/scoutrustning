package auth

import (
	"encoding/json"
	"testing"
)

func TestTroopClaimsRoleless(t *testing.T) {
	var ms tokenMemberships
	if err := json.Unmarshal([]byte(`{"troops": {
		"empty":   {"name": "A", "groupId": 766, "roles": []},
		"null":    {"name": "B", "groupId": 766, "roles": null},
		"missing": {"name": "C", "groupId": null},
		"leader":  {"name": "D", "groupId": 766, "roles": [{"id": 1, "key": "leader", "name": "Ledare"}]},
		"other":   {"name": "E", "roles": [{"id": 2, "key": "anything"}]}
	}}`), &ms); err != nil {
		t.Fatal(err)
	}

	want := map[string]bool{"empty": true, "null": true, "missing": true, "leader": false, "other": false}
	claims := troopClaims(ms.Troops)
	if len(claims) != len(want) {
		t.Fatalf("got %d claims, want %d", len(claims), len(want))
	}
	for _, c := range claims {
		if c.Roleless != want[c.ID] {
			t.Errorf("troop %q: roleless = %v, want %v", c.ID, c.Roleless, want[c.ID])
		}
	}
}
