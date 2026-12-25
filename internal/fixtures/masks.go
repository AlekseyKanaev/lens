package fixtures

// Masks shows the compact built-in rules. For easy comparison, try each
// field with the same input, "ABCDEFGHIJKLMNOP".
type Masks struct {
	Full       string `lens:"mask"`     // ***
	Symmetric  string `lens:"mask=3"`   // ABC***NOP
	Asymmetric string `lens:"mask=6,4"` // ABCDEF***MNOP
	Prefix     string `lens:"mask=6,0"` // ABCDEF***
	Suffix     string `lens:"mask=0,4"` // ***MNOP
}
