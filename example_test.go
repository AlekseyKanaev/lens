package lens_test

import (
	"fmt"

	"github.com/AlekseyKanaev/lens"
)

func ExampleMask() {
	fmt.Println(lens.Mask("Émile雪", 1, 1))
	fmt.Println(lens.Mask("1234", 0, 4))
	// Output:
	// É***雪
	// ***
}

func ExampleMaskEmail() {
	fmt.Println(lens.MaskEmail("alice@example.com"))
	fmt.Println(lens.MaskEmail("incomplete"))
	// Output:
	// a***@example.com true
	// [REDACTED] false
}
