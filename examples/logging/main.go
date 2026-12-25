// Command logging shows how to log a delivery with per-recipient redaction.
package main

import (
	"log/slog"
	"os"
)

//go:generate go run ../../cmd/lensgen

//lens:generate
type Delivery struct {
	Recipients []string `json:"recipients" lens:"[]mask=email"`
	Token      string   `lens-all:"-"`
}

func main() {
	// Drop the timestamp to make this example reproducible.
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		},
	}))
	delivery := Delivery{
		Recipients: []string{"alice@example.com", "invalid", "bob@example.org"},
		Token:      "private-token",
	}
	logger.Info("queued", delivery.Lens().Slog())
}
