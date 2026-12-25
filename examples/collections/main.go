// Command collections masks individual elements and both sides of a map.
package main

import (
	"encoding/json"
	"log"
	"os"
	"sort"
)

//go:generate go run ../../cmd/lensgen

//lens:generate
type Batch struct {
	Emails []string          `json:"emails" lens:"[]mask=email"`
	Codes  [2]string         `json:"codes" lens:"[]mask=0,2"`
	Label  []byte            `json:"label" lens:"text|mask=0,1"`
	Tokens map[string]string `json:"tokens" lens:"map[mask=email]mask=0,4"`
}

func main() {
	batch := Batch{
		Emails: []string{"bob@example.com", "invalid"},
		Codes:  [2]string{"code-12", "code-34"},
		Label:  []byte("café"),
		Tokens: map[string]string{
			"alice@example.com": "token-1234",
			"anna@example.com":  "token-5678",
		},
	}
	view := batch.Lens()

	// Both keys become a***@example.com. Lens keeps both entries in a slice.
	// Sort the projected values only to make this example reproducible.
	sort.Slice(view.Tokens, func(i, j int) bool {
		return view.Tokens[i].Value < view.Tokens[j].Value
	})
	if err := json.NewEncoder(os.Stdout).Encode(view); err != nil {
		log.Fatal(err)
	}
}
