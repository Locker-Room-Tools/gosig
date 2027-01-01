package gosig_test

import (
	"context"
	"fmt"

	"github.com/Locker-Room-Tools/gosig"
)

func ExampleAppend() {
	files := gosig.Files{
		"go.mod":   []byte("module example.org/store\ngo 1.26\n"),
		"store.go": []byte("package store\nfunc Get(id int) {}\nfunc use() { Get(1) }\n"),
	}
	arg := "false"
	result, err := gosig.Append(context.Background(), files, gosig.AppendParameter{
		File: "store.go", Symbol: "Get(int)",
		Name: "refresh", Type: "bool", Argument: &arg,
	})
	if err != nil {
		panic(err)
	}
	for _, change := range result.Changes {
		fmt.Printf("%s\n%s", change.Path, change.Data)
	}
	// Output:
	// store.go
	// package store
	// func Get(id int, refresh bool) {}
	// func use() { Get(1, false) }
}
