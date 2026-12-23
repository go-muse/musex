package musicxml_test

import (
	"fmt"
	"strings"

	"github.com/go-muse/musex/format/musicxml"
)

func ExampleInput() {
	r, err := musicxml.ImportXML(strings.NewReader(`<opus version="4.0"><title>Collection</title></opus>`))
	if err != nil {
		panic(err)
	}
	f, found := r.Input.Field(musicxml.InputAddress{Path: "/opus/title"})
	if !found || f.Text == nil {
		panic("title unavailable")
	}
	fmt.Println(r.Input.Kind(), r.Input.Root(), r.Input.IsSet())
	fmt.Println(*f.Text)
	*f.Text = "caller edit"
	f, _ = r.Input.Field(f.Address)
	fmt.Println(*f.Text)
	// Output:
	// xml opus true
	// Collection
	// Collection
}
