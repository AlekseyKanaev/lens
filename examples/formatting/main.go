// Command formatting combines local functions with a built-in mask.
package main

import (
	"errors"
	"fmt"
	"strings"
)

//go:generate go run ../../cmd/lensgen

//lens:generate
type Transfer struct {
	Account string `lens:"@trim|@accountDigits=AC,8|mask=0,4"`
}

func trim(value string) string { return strings.TrimSpace(value) }

// Lens binds AC as a string and 8 as an integer using this signature.
func accountDigits(value, prefix string, width int) (string, error) {
	digits, ok := strings.CutPrefix(value, prefix+"-")
	if !ok || len(digits) != width || strings.Trim(digits, "0123456789") != "" {
		return "", errors.New("invalid account")
	}
	return digits, nil
}

func main() {
	for _, value := range []string{"  AC-12345678  ", "AC-12"} {
		transfer := Transfer{Account: value}
		// On error Lens stops the chain and redacts the field.
		fmt.Println(transfer.Lens().Account)
	}
}
