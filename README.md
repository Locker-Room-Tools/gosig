# gosig

Compute Go refactoring edits from an in-memory module snapshot. The caller
owns the working tree, validation before commit, persistence and undo.

- `Append` adds a required trailing parameter and checks direct callers with
  the Go type checker.
- `Rename` runs gopls in a temporary directory, verifies its edits against
  typed references and checks the new bindings.

## Try it

Use Go 1.26 and keep the module's dependencies in the local Go cache.
Rename also requires `gopls` on PATH (tested with v0.24.0).

```sh
go get github.com/Locker-Room-Tools/gosig@main
```

```go
package main

import (
    "context"
    "fmt"
    "log"

    "github.com/Locker-Room-Tools/gosig"
)

func main() {
    files := gosig.Files{
        "go.mod": []byte("module example.org/store\ngo 1.26\n"),
        "store.go": []byte("package store\nfunc Get(id int) {}\nfunc use() { Get(1) }\n"),
    }
    arg := "false"
    result, err := gosig.Append(context.Background(), files, gosig.AppendParameter{
        File: "store.go", Symbol: "Get(int)",
        Name: "refresh", Type: "bool", Argument: &arg,
    })
    if err != nil {
        log.Fatal(err)
    }
    for _, change := range result.Changes {
        fmt.Printf("%s\n%s", change.Path, change.Data)
    }
}
```

The example changes the declaration to `Get(id int, refresh bool)` and the
call to `Get(1, false)`. For a method, include its receiver and parameter
types, for example `*Store.Get(int)`. Use the same selector with
`gosig.Rename(ctx, files, "store.go", "*Store.Get(int)", "Fetch")`.

## Contract

Provide a complete snapshot of one trusted module, with slash-separated
relative paths and non-nil bytes for regular files. Keep the snapshot
immutable until the call returns. The library stages temporary files and
invokes local Go tools. Use a context deadline to bound analysis.

A successful candidate contains full replacement bytes for changed files in
path order. Check that the input tree is still current before applying them.
Errors return no edits. Use `errors.As` with `gosig.Refusal` to inspect
reasons such as `unsupported` or `signature_conflict`.

A nil `Argument` changes the declaration alone. Each affected call produces
a `missing_argument` diagnostic with a one-based line and byte column in the
original file. The result needs follow-up edits before it builds. An explicit
empty expression is invalid. If supplied, `Position` must equal the current
parameter count.

## Scope

Analysis covers the default build and the integration tag when declared.
It cannot verify callers outside the module, reflection, or business intent.
Check that a shared expression has the intended meaning and effects at every
call. Append rejects indirect references, variadic declarations, generic
functions and unnamed parameters. Workspaces, nested modules, vendoring
and local module replacements are unsupported.

Run `go test -race ./...` to check the library. The gopls test skips when
the executable is unavailable.

Extracted from [Omform](https://github.com/Locker-Room-Tools/omform).
Distributed under the [MIT license](LICENSE).
