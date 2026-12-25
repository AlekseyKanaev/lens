package fixtures

// AccountEvent uses the same custom function with different disclosure limits.
// For AC-12345678, the default view shows AC-***78, audit shows AC-***5678,
// and debug omits the account entirely.
type AccountEvent struct {
	ID      int64  `json:"id" lens-all:"show"`
	Account string `json:"account" lens-all:"@maskAccount=2" lens-audit:"@maskAccount=4" lens-debug:"-"`
}
