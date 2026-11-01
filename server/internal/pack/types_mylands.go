package pack

import (
	"bytes"
	"encoding/json"
)

// Num is a numeric parameter with an optional per-race override.
// JSON form: a plain number, or {"base": N, "races": {"<raceId>": M}}.
type Num struct {
	Base  float64
	Races map[string]float64
}

// For returns the value for race, or Base when the race has no override.
func (n Num) For(race string) float64 {
	if v, ok := n.Races[race]; ok {
		return v
	}
	return n.Base
}

func (n Num) MarshalJSON() ([]byte, error) {
	if len(n.Races) == 0 {
		return json.Marshal(n.Base)
	}
	return json.Marshal(struct {
		Base  float64            `json:"base"`
		Races map[string]float64 `json:"races"`
	}{n.Base, n.Races})
}

func (n *Num) UnmarshalJSON(b []byte) error {
	if t := bytes.TrimSpace(b); len(t) > 0 && t[0] != '{' {
		*n = Num{}
		return json.Unmarshal(b, &n.Base)
	}
	var o struct {
		Base  float64            `json:"base"`
		Races map[string]float64 `json:"races"`
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields() // custom unmarshalers do not inherit the parent's strictness
	if err := dec.Decode(&o); err != nil {
		return err
	}
	*n = Num{Base: o.Base, Races: o.Races}
	return nil
}

// CrystalType is a pack-defined crystal class. Tier orders crystals by rarity.
type CrystalType struct {
	ID   string `json:"id"`
	Tier int    `json:"tier"`
}

// BuildingTable holds explicit per-level data for one building (levels 1..9).
type BuildingTable struct {
	Building string          `json:"building"`
	Levels   []BuildingLevel `json:"levels"`
}

// BuildingLevel is one row of a level table. An absent cost key means "not required".
// Crystal quantities are PROPOSED design values chosen by the pack author.
type BuildingLevel struct {
	Level       int            `json:"level"`
	Cost        Amounts        `json:"cost,omitempty"`
	Crystals    Amounts        `json:"crystals,omitempty"`
	TimeSeconds int64          `json:"timeSeconds,omitempty"`
	Effects     map[string]Num `json:"effects,omitempty"` // building-specific named numbers
	// Overrides replaces named effects for one server profile id (economic, tactical, ...).
	Overrides map[string]map[string]Num `json:"overrides,omitempty"`
}

// ParamDef declares a server profile parameter and its allowed range.
type ParamDef struct {
	ID      string  `json:"id"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
	Default float64 `json:"default"`
	// Proposed marks a range chosen by the pack author; the source gives no bounds.
	Proposed bool `json:"proposed,omitempty"`
}

// ServerProfile sets named multipliers (production, upkeep, speeds) by ParamDef id.
type ServerProfile struct {
	ID          string             `json:"id"`
	Name        LocText            `json:"name,omitempty"`
	Desc        LocText            `json:"desc,omitempty"` // differences confirmed by the source
	Multipliers map[string]float64 `json:"multipliers"`
	// Default marks the profile used when the server config names none.
	// A default profile must be Proposed: the source only calls it the comparison base.
	Default  bool `json:"default,omitempty"`
	Proposed bool `json:"proposed,omitempty"`
}

// NeutralNames is the Names key for monsters, which belong to no race.
const NeutralNames = "monsters"

// UnitDef is a unit by category and level 1..4 with a parameter table.
type UnitDef struct {
	ID       string         `json:"id"`
	Category string         `json:"category"`
	Level    int            `json:"level"`
	Params   map[string]Num `json:"params"` // attackMin, attackMax, health, upkeep, population, rating, ...
	Cost     Amounts        `json:"cost,omitempty"`
	// Names holds roster names per race id; NeutralNames is the key for monsters.
	Names map[string]LocText `json:"names,omitempty"`
	// Overrides replaces parameters or cost for one server profile id.
	Overrides map[string]UnitOverride `json:"overrides,omitempty"`
}

type UnitOverride struct {
	Params map[string]Num `json:"params,omitempty"`
	Cost   Amounts        `json:"cost,omitempty"`
}

// Service is a paid service priced in Params.PremiumResource.
// Proposed marks values that are not confirmed by the source.
type Service struct {
	ID       string         `json:"id"`
	Group    string         `json:"group"`
	Name     LocText        `json:"name,omitempty"`
	Proposed bool           `json:"proposed,omitempty"`
	Params   map[string]Num `json:"params,omitempty"` // e.g. attackLockoutSeconds
	// Renewal is the stacking rule. Levels run from weakest to strongest.
	Renewal string         `json:"renewal,omitempty"`
	Levels  []ServiceLevel `json:"levels"`
	// ForbiddenUnderSiege: the engine refuses to order this (instant) service while an
	// attack on the player is open. Optional; absent means allowed (GAME_RULES R-PAY-6).
	ForbiddenUnderSiege bool `json:"forbiddenUnderSiege,omitempty"`
}

// RenewalUpgradeReplaces: an active stronger level cannot be extended by a weaker one;
// buying a stronger level cancels the previous effect (BlackPearl). The engine enforces it.
const RenewalUpgradeReplaces = "upgrade_replaces"

// ServiceLevel: PriceUnknown and DurationUnknown mean the source gives no value; the number stays absent.
type ServiceLevel struct {
	Price           int64 `json:"price,omitempty"`
	PriceUnknown    bool  `json:"priceUnknown,omitempty"`
	DurationSeconds int64 `json:"durationSeconds,omitempty"`
	DurationUnknown bool  `json:"durationUnknown,omitempty"`
	CooldownMonths  int   `json:"cooldownMonths,omitempty"` // minimum gap before the next purchase
}

// MapGeometry describes the empire grid. Kingdom address is x-y, field address x-y-n.
type MapGeometry struct {
	EmpireWidth   int  `json:"empireWidth"`
	EmpireHeight  int  `json:"empireHeight"`
	KingdomWidth  int  `json:"kingdomWidth"`
	KingdomHeight int  `json:"kingdomHeight"`
	Proposed      bool `json:"proposed,omitempty"`
}

func (g MapGeometry) FieldsPerKingdom() int { return g.KingdomWidth * g.KingdomHeight }

// CityLayout holds the city cell rules (WORLD W-02). The numbers come from the pack.
type CityLayout struct {
	StartCells   int   `json:"startCells"`   // cells of a newly founded city
	CapitalCells int   `json:"capitalCells"` // cells of the capital
	MaxByLevel   []int `json:"maxByLevel"`   // maximum cells for city level 1..N (ascending)
	ExtraCities  int   `json:"extraCities"`  // cities allowed besides the capital
	// LevelBuilding is the building whose level is the city level (PROPOSED P-005).
	LevelBuilding string `json:"levelBuilding,omitempty"`
	// FieldLevelWeights are the weights of field levels 1..N when a map field is generated (PROPOSED P-009).
	FieldLevelWeights []int `json:"fieldLevelWeights,omitempty"`
	// ExpandCost is the stock paid for one cell of expansion, per resource (source: 25000 science).
	ExpandCost map[string]int64 `json:"expandCost,omitempty"`
	// CellKinds and CapitalCellKinds set how many cells of a new city or of the capital hold a deposit of a
	// resource or are dead (the key "dead"), PROPOSED P-058. Villages have their own quotas.
	CellKinds        map[string]int `json:"cellKinds,omitempty"`
	CapitalCellKinds map[string]int `json:"capitalCellKinds,omitempty"`
	// DepositBuildings maps a building to the deposit it needs; it stands only on a free cell with that
	// deposit (PROPOSED P-061, source: quarry, mill, ore mine and gold mine).
	DepositBuildings map[string]string `json:"depositBuildings,omitempty"`
	// DepositFreeTech is the science that lifts the deposit rule (source: Land arrangement). Empty: nobody has it.
	DepositFreeTech string `json:"depositFreeTech,omitempty"`
	// TerraformBuilding is the building whose table effect terraformSeconds is the time to free one dead cell (P-063).
	TerraformBuilding string `json:"terraformBuilding,omitempty"`
}

// EstateKinds are the kinds of outer estate (GAME_RULES R-EST). Mines are Quarry, Adit and Gold vein.
var EstateKinds = map[string]bool{"mine": true, "pit": true, "lake": true, "grail": true}

// EstateDef describes one type of outer estate (ML-M02, PROPOSED P-034..P-040).
// Lists such as PerHour and Cells have one entry per estate level.
type EstateDef struct {
	ID       string  `json:"id"`
	Kind     string  `json:"kind"`
	Name     LocText `json:"name,omitempty"`
	Proposed bool    `json:"proposed,omitempty"`
	// Resource is the produced resource. Without it the estate picks one of ResourcePool at spawn.
	Resource     string   `json:"resource,omitempty"`
	ResourcePool []string `json:"resourcePool,omitempty"`
	// LevelWeights are the spawn weights of levels 1..N. Empty means a single level.
	LevelWeights []int `json:"levelWeights,omitempty"`
	// PerHour maps a resource to the whole units per hour for each level.
	PerHour map[string][]int64 `json:"perHour"`
	// Cells is the number of building cells per level. Zero means no new buildings.
	Cells []int `json:"cells"`
	// LifetimeDays is the [min, max] life of a spawned estate in days.
	LifetimeDays [2]int `json:"lifetimeDays"`
	Renewable    bool   `json:"renewable,omitempty"`
	Tunnel       bool   `json:"tunnel,omitempty"`
	Hidden       bool   `json:"hidden,omitempty"`
	// SiteWeight is the weight of the type when a site is generated; 0 means never generated.
	SiteWeight       int            `json:"siteWeight,omitempty"`
	StartBuildings   map[string]int `json:"startBuildings,omitempty"`
	BuildingCaps     map[string]int `json:"buildingCaps,omitempty"`
	AllowedBuildings []string       `json:"allowedBuildings,omitempty"`
}

// Levels is the number of levels of the estate type.
func (d *EstateDef) Levels() int { return max(1, len(d.LevelWeights)) }

// EstateRenewal prices the renewal: Base × Growth^(n−1) pearls for n-th renewal, Days added each time.
type EstateRenewal struct {
	Base   int64   `json:"base"`
	Growth float64 `json:"growth"`
	Days   int     `json:"days"`
}

// EstateParams are the pack-wide estate rules (PROPOSED P-041, P-044, P-045, P-047).
type EstateParams struct {
	// SiteChancePermille is the chance per free tile that a site is generated (20 = 2 percent).
	SiteChancePermille int           `json:"siteChancePermille"`
	Renewal            EstateRenewal `json:"renewal"`
	// DefensiveBuildings block a capture while any of them stands at level 1 or higher.
	DefensiveBuildings []string `json:"defensiveBuildings,omitempty"`
	// CaptureDamageLevels is how many levels every estate building loses on capture.
	CaptureDamageLevels int `json:"captureDamageLevels"`
}

// VillageParams are the rules of the villages of a city (ML-M02, PROPOSED P-028, P-032, P-064..P-071).
// A village belongs to one city until the kingdom grid exists (ML-M03).
type VillageParams struct {
	// Count is the number of villages per city.
	Count int `json:"count"`
	// Cells lists the cells of one village: a deposit resource id, or "" for a plain cell.
	Cells []string `json:"cells"`
	// Buildings may stand in a village. A deposit building needs a cell with its deposit (cityLayout.depositBuildings).
	Buildings []string `json:"buildings"`
	// RequiresTech is the science that opens village building. Empty = no check (P-066).
	RequiresTech string `json:"requiresTech,omitempty"`
	// YieldBonusPct is added to the production of a village building (P-032).
	YieldBonusPct int `json:"yieldBonusPct"`
	// DecaySeconds is the time a closed gate needs to take 100 durability points (P-068).
	DecaySeconds int64 `json:"decaySeconds"`
	// RepairPct is the share of the build cost and time that repairs a fully broken building (P-071).
	RepairPct int `json:"repairPct"`
}

// BuildingLevelRow returns the level table row of a building, or nil when the pack has no table or level for it.
func (p *Pack) BuildingLevelRow(building string, level int) *BuildingLevel {
	for i := range p.BuildingTables {
		if p.BuildingTables[i].Building != building {
			continue
		}
		for j := range p.BuildingTables[i].Levels {
			if p.BuildingTables[i].Levels[j].Level == level {
				return &p.BuildingTables[i].Levels[j]
			}
		}
	}
	return nil
}
