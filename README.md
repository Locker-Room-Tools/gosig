# gosig

[![Go Reference](https://pkg.go.dev/badge/github.com/Locker-Room-Tools/gosig.svg)](https://pkg.go.dev/github.com/Locker-Room-Tools/gosig)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Compute Go refactorings from a module snapshot. Get replacement files and
diagnostics back without changing your working tree.

```diff
-func Get(id int) {}
-func use() { Get(1) }
+func Get(id int, refresh bool) {}
+func use() { Get(1, false) }
```

| Operation | Target | How it works |
| --- | --- | --- |
| [Append](#append-a-parameter) | Function or method | Adds a trailing parameter and checks direct calls with the Go type checker |
| [Rename](#rename-a-symbol) | Function, method or defined type | Runs gopls on a private copy and verifies that references still bind to the same declaration |

[Runnable Go example](example_test.go) · [Local CLI](cmd/gosig/README.md) · [Limits](#limits)

## Install

Use Go 1.26 and cache the target module's dependencies locally.
Only Rename needs `gopls` on PATH (tested with v0.24.0).

```sh
go get github.com/Locker-Room-Tools/gosig@main
```

## Append a parameter

Pass a complete, trusted module as `gosig.Files`. Use slash-separated paths
relative to the module root and non-nil bytes for regular files.

```go
files := gosig.Files{
    "go.mod":   []byte("module example.org/store\ngo 1.26\n"),
    "store.go": []byte("package store\nfunc Get(id int) {}\nfunc use() { Get(1) }\n"),
}
arg := "false"
result, err := gosig.Append(ctx, files, gosig.AppendParameter{
    File: "store.go", Symbol: "Get(int)",
    Name: "refresh", Type: "bool", Argument: &arg,
})
```

| Argument | Result |
| --- | --- |
| Pointer to an expression | Insert that expression at every direct call. Check its meaning and side effects at each site. |
| `nil` | Change the declaration alone. Each affected call gets a `missing_argument` diagnostic. |
| Pointer to an empty string | Return `invalid_argument` with no edits. |

Leave `Position` unset or supply the current parameter count.

## Rename a symbol

Use the original parameter types without parameter names. Include the
receiver for a method (`*Store.Get(int)`) or use `type Store` for a defined type.

```go
result, err := gosig.Rename(ctx, files, "store.go", "Get(int)", "Fetch")
```

## Handle the result

1. Check `err`. Errors return no edits. Use `errors.As` with `gosig.Refusal`
   for reasons such as `unsupported` or `signature_conflict`.
2. Inspect `result.Diagnostics`. A missing argument requires a follow-up
   edit before the code builds. Locations use one-based lines and byte
   columns in the original file.
3. Review `result.Changes` in path order. Each `Data` field contains the
   entire replacement file. Verify the input is still current before
   writing. Your application owns persistence and undo.

## Limits

Keep inputs immutable during analysis. Set a context deadline to bound local
Go tooling. Analysis covers the default build and the integration tag when
declared. It cannot verify external callers, reflection or business intent.

Append rejects indirect references, variadic declarations, generic functions
and unnamed parameters. Workspaces, nested modules, vendoring and local
module replacements are unsupported.

## Development

Run `go test -race ./...` and `go vet ./...`. The gopls test skips when the
executable is unavailable. The root package implements both operations.
The [command](cmd/gosig) imports the same public API as any other caller.

Extracted from [Omform](https://github.com/Locker-Room-Tools/omform).
Distributed under the [MIT license](LICENSE).

Pull requests into `dev` and `main` run formatting, vet and tests on Linux.
Checks into `main` also install gopls for the Rename test. Documentation-only
changes to Markdown or LICENSE skip CI.
