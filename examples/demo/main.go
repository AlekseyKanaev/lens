// Command demo shows the same input through three generated Lens views.
package main

import (
	"fmt"
	"os"

	"github.com/AlekseyKanaev/lens/examples/config"
)

func main() {
	user := accounts.User{
		ID: 7, Email: "alice@example.com", Password: "private", TraceID: "req-42",
		Profile: &accounts.Profile{Country: "DE", Region: "Berlin"},
	}
	show("default", user.Lens())
	show("audit", user.LensAudit())
	show("debug", user.LensDebug())

	user.Email = "invalid"
	show("invalid", user.Lens())
}

func show(name string, view interface{ JSON() ([]byte, error) }) {
	b, err := view.JSON()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("%-8s %s\n", name, b)
}
