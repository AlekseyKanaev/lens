// Command projections writes the default, audit and debug views of one event.
package main

import (
	"encoding/json"
	"log"
	"os"
)

//go:generate go run ../../cmd/lensgen

//lens:generate
type Event struct {
	ID      int64  `json:"id" lens-all:"show"`
	Account string `json:"account" lens-all:"mask=0,2" lens-audit:"mask=0,4" lens-debug:"-"`
	TraceID string `json:"trace_id" lens:"-" lens-audit:"-" lens-debug:"show"`
	Token   string `lens-all:"-"`
}

func main() {
	event := Event{ID: 7, Account: "AC-12345678", TraceID: "trace-42", Token: "private-token"}
	enc := json.NewEncoder(os.Stdout)
	for _, view := range []any{event.Lens(), event.LensAudit(), event.LensDebug()} {
		if err := enc.Encode(view); err != nil {
			log.Fatal(err)
		}
	}
}
