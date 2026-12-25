package fixtures

import "strings"

// Contact exercises independent views and a three-step transformation.
type Contact struct {
	ID      string `json:"id" lens-all:"show"`
	Account string `json:"account" lens-all:"@maskAccount=2" lens-audit:"@maskAccount=4" lens-debug:"-"`
	Name    string `json:"name" lens:"@trim|@uppercase|mask=2"`
}

func trim(s string) string      { return strings.TrimSpace(s) }
func uppercase(s string) string { return strings.ToUpper(s) }

const redacted = "[REDACTED]"
