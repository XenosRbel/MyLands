package rules

// Healer is a surviving healer group. Capacity is units revived per healer
// (pack data, e.g. 1..4 by level). Healers revived in this battle are not passed in.
type Healer struct {
	Owner    string
	Count    int64
	Capacity int64
}

// Fallen is a group of dead units, in left-to-right order.
type Fallen struct {
	Owner string
	Dead  int64
}

// Resurrect returns revived units per Fallen entry (R-CMB-16). Healers act in
// order. Each healer group revives its own owner's dead first, then allied
// dead. Inside a pass it revives one unit per group, left to right, cycling.
func Resurrect(healers []Healer, fallen []Fallen) []int64 {
	rev := make([]int64, len(fallen))
	left := func(i int) int64 { return fallen[i].Dead - rev[i] }
	pass := func(quota *int64, own bool, owner string) {
		for *quota > 0 {
			moved := false
			for i := range fallen {
				if *quota == 0 {
					break
				}
				if (fallen[i].Owner == owner) == own && left(i) > 0 {
					rev[i]++
					*quota--
					moved = true
				}
			}
			if !moved {
				return
			}
		}
	}
	for _, h := range healers {
		q := h.Count * h.Capacity
		pass(&q, true, h.Owner)
		pass(&q, false, h.Owner)
	}
	return rev
}
