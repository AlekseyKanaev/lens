package fixtures

import "time"

// Export combines built-in rules and custom functions from rules.go.
type Export struct {
	Reference string    `json:"reference" lens:"mask=2,3"`
	Account   string    `json:"account" lens-all:"@maskAccount=4" lens-debug:"-"`
	Bytes     int64     `lens:"@formatSize=KiB,2,name=size" lens-debug:"show,name=bytes"`
	CreatedAt time.Time `lens-audit:"@formatDate=\"Jan 2, 2006\",name=date"`
	Token     string    `lens-all:"-"`
}
