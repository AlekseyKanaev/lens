package fixtures

// RecipientBatch illustrates the explicit [] prefix for slices and arrays.
// Each prefix descends one level. Field options apply to the whole collection.
type RecipientBatch struct {
	Emails  []string            `json:"emails" lens-all:"[]mask=email" lens-debug:"len,name=recipient_count"`
	Codes   [2]string           `json:"codes" lens:"[]@trim|mask=0,4"`
	Consent []*bool             `lens:"[]present,name=consent_set"`
	Groups  [][]string          `lens:"len,name=group_count" lens-audit:"[]len,name=group_sizes" lens-debug:"[][]len,name=label_lengths"`
	ByTeam  map[string][]string `json:"by_team" lens:"map[show][]mask=email,omitempty"`
	Headers []map[string]string `json:"headers" lens:"[]map[show]mask"`
}
