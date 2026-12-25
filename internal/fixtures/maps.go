package fixtures

// AccountDirectory illustrates the map[key rule]value rule syntax.
// Each view selects a complete rule for the field.
type AccountDirectory struct {
	Tokens    map[string]string    `json:"tokens" lens-all:"map[show]mask=0,4" lens-audit:"map[-]mask=0,4,name=suffixes" lens-debug:"map[show]-,name=services"`
	ByEmail   map[string]string    `json:"by_email" lens-all:"map[mask=email]mask=0,4" lens-debug:"len,name=account_count"`
	ByAccount map[string]string    `json:"by_account" lens:"map[@trim|@maskAccount=2]@trim|mask=0,4,omitempty" lens-audit:"-" lens-debug:"-"`
	ByRegion  map[string][]Address `json:"by_region" lens-all:"map[show]show"`
	ByID      map[int][]Address    `json:"by_id" lens-all:"map[show]len"`
}

// ContactIndex projects only addresses by default and only masked emails in
// audit. The audit view skips Address entirely.
type ContactIndex struct {
	ByEmail map[string]Address `lens-all:"map[-]show,name=addresses" lens-audit:"map[mask=email]-,name=recipients" lens-debug:"-"`
}
