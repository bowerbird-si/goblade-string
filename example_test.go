package stringblade_test

import (
	"fmt"

	"github.com/bowerbird-si/goblade-string"
)

func Example() {
	blade, err := stringblade.New()
	if err != nil {
		panic(err)
	}
	html, err := blade.RenderStr("Hello {{ name }}", map[string]any{"name": "<visitor>"})
	if err != nil {
		panic(err)
	}
	fmt.Println(html)
	// Output: Hello &lt;visitor&gt;
}

func ExampleRestrictedBlade_RenderScoped() {
	blade, err := stringblade.NewRestricted()
	if err != nil {
		panic(err)
	}
	output, err := blade.RenderScoped("audience-7", "Hello {{ name }}", map[string]any{"name": "<visitor>"})
	if err != nil {
		panic(err)
	}
	fmt.Println(output)
	// Output: Hello &lt;visitor&gt;
}
