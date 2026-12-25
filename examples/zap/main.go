// Command zap logs two views under distinct keys using the optional Zap adapter.
package main

import "go.uber.org/zap"

//go:generate go tool lensgen

//lens:generate
type User struct {
	ID    int      `json:"id" lens:"show"`
	Email string   `json:"email" lens:"mask=email"`
	CC    []string `json:"cc" lens:"[]mask=email,omitempty"`
	Token string   `lens:"-"`
}

func main() {
	logger := zap.NewExample()
	user := User{ID: 7, Email: "alice@example.com", Token: "private-token"}
	owner := User{ID: 8, Email: "invalid"}
	logger.Info("request", user.Lens().Zap(), owner.Lens().Zap("owner"))
}
