# gosig CLI

Preview a trailing parameter change in a trusted, local Go module.
The command reads the module and prints a candidate. It never applies edits.

From the gosig checkout, try this self-contained example in a POSIX shell.

```sh
root=$(mktemp -d)
printf 'module example.org/store\ngo 1.26\n' > "$root/go.mod"
printf 'package store\nfunc Get(id int) {}\nfunc use() { Get(1) }\n' > "$root/store.go"

go run ./cmd/gosig append-parameter --root "$root" --file store.go \
  --symbol 'Get(int)' --name refresh --type bool --argument false
```

Omit `--argument false` to see which calls need an argument.
Use `go run ./cmd/gosig --help` for the command syntax.

- **Exit 0** — stdout contains a JSON [candidate](../../README.md#handle-the-result).
  Check `Diagnostics` even on success. Each `Changes[].Data` contains a
  base64-encoded replacement file. **This output contains source code.**
  Keep it out of shared logs and outside the input module.
- **Exit 1** — the built command returns a refusal such as
  `{"reason":"invalid_argument"}` on stderr, with no candidate.

The command skips Git metadata and rejects symbolic links and special files.
Use a trusted, stable directory with cached dependencies. The JSON format
is experimental. Output size depends on complete file sizes. In a three-file
example with four calls, the candidate took 24,518 bytes with an argument
and 3,545 bytes with just the declaration and four diagnostics.
