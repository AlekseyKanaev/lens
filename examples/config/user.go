// Package accounts illustrates the strict configuration in lens.json.
package accounts

//go:generate go run ../../cmd/lensgen

type User struct {
	ID       int64    `json:"id" lens-all:"show"`
	Email    string   `json:"email" lens-all:"mask=email" lens-audit:"show" lens-debug:"-"`
	Password string   `lens-all:"-"`
	TraceID  string   `json:"trace_id" lens:"-" lens-audit:"-" lens-debug:"show"`
	Profile  *Profile `json:"profile" lens-all:"show,omitempty" lens-debug:"-"`
}

// Profile is reached only by the default and audit views of User.
type Profile struct {
	Country string `json:"country" lens-all:"show"`
	Region  string `json:"region" lens:"-" lens-audit:"show"`
}
