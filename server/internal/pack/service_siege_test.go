package pack

import (
	"encoding/json"
	"strings"
	"testing"
)

// forbiddenUnderSiege is optional and additive (ML-M15, GAME_RULES R-PAY-6).
func TestServiceForbiddenUnderSiegeField(t *testing.T) {
	p := withMyLands(t)
	p.Services = []Service{{ID: "rush", Group: "instant", ForbiddenUnderSiege: true,
		Levels: []ServiceLevel{{Price: 5, DurationSeconds: 60}}}}
	if _, err := Build(p); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(p.Services[0])
	if err != nil || !strings.Contains(string(b), `"forbiddenUnderSiege":true`) {
		t.Fatalf("flag not serialised: %s %v", b, err)
	}
	b, _ = json.Marshal(Service{ID: "x", Group: "g", Levels: []ServiceLevel{{Price: 1, DurationSeconds: 1}}})
	if strings.Contains(string(b), "forbiddenUnderSiege") {
		t.Fatalf("absent flag must stay absent: %s", b)
	}
	var s Service
	dec := json.NewDecoder(strings.NewReader(`{"id":"x","group":"g","forbiddenUnderSiege":"yes","levels":[]}`))
	if err := dec.Decode(&s); err == nil {
		t.Fatal("non-boolean flag accepted")
	}
}
