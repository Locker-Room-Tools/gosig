// Command gosig prints a Go refactoring candidate without applying it.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/Locker-Room-Tools/gosig"
)

const usage = `gosig append-parameter --root DIR --file PATH --symbol SIGNATURE --name NAME --type TYPE [--argument EXPR]

Use a trusted Go module and a slash-separated file path relative to its root.
Example: gosig append-parameter --root . --file store.go --symbol 'Get(int)' --name refresh --type bool --argument false

Print JSON with complete replacement files (base64) to stdout. No files are changed.
Omit --argument to change only the declaration and report calls needing an argument.`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, out, errOut io.Writer) int {
	help := args
	if len(args) == 2 && args[0] == "append-parameter" {
		help = args[1:]
	}
	if len(help) == 1 && (help[0] == "--help" || help[0] == "-h") {
		fmt.Fprintln(out, usage)
		return 0
	}
	candidate, err := compute(ctx, args)
	if err != nil {
		reason := gosig.Refusal("engine_failed")
		if errors.Is(err, context.Canceled) {
			reason = "cancelled"
		} else {
			errors.As(err, &reason)
		}
		json.NewEncoder(errOut).Encode(map[string]string{"reason": string(reason)})
		return 1
	}
	if json.NewEncoder(out).Encode(candidate) != nil {
		return 1
	}
	return 0
}

func compute(ctx context.Context, args []string) (gosig.Candidate, error) {
	const invalid = gosig.Refusal("invalid_argument")
	if len(args) == 0 || args[0] != "append-parameter" {
		return gosig.Candidate{}, invalid
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	values := map[string]string{}
	for _, key := range []string{"root", "file", "symbol", "name", "type", "argument"} {
		flags.Func(key, "", func(value string) error {
			if values[key] != "" || strings.TrimSpace(value) == "" || strings.HasPrefix(value, "--") {
				return invalid
			}
			values[key] = value
			return nil
		})
	}
	if flags.Parse(args[1:]) != nil || flags.NArg() != 0 {
		return gosig.Candidate{}, invalid
	}
	file := values["file"]
	p := gosig.AppendParameter{File: file, Symbol: values["symbol"], Name: values["name"], Type: values["type"]}
	if values["root"] == "" || p.Symbol == "" || p.Name == "" || p.Type == "" {
		return gosig.Candidate{}, invalid
	}
	if !fs.ValidPath(file) || !strings.HasSuffix(file, ".go") || strings.ContainsAny(file, "\\\x00") || !filepath.IsLocal(file) {
		return gosig.Candidate{}, invalid
	}
	if arg, ok := values["argument"]; ok {
		p.Argument = &arg
	}
	files, err := snapshot(ctx, values["root"])
	if err != nil {
		return gosig.Candidate{}, err
	}
	return gosig.Append(ctx, files, p)
}

func snapshot(ctx context.Context, dir string) (gosig.Files, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, gosig.Refusal("incomplete_project")
	}
	defer root.Close()
	tree := root.FS()
	files := gosig.Files{}
	err = fs.WalkDir(tree, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.Name() == ".git" && (d.IsDir() || d.Type().IsRegular()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return gosig.Refusal("unsupported_go_layout")
		}
		files[path], err = fs.ReadFile(tree, path)
		return err
	})
	if err != nil {
		if errors.Is(err, gosig.Refusal("unsupported_go_layout")) || ctx.Err() != nil {
			return nil, err
		}
		return nil, gosig.Refusal("incomplete_project")
	}
	return files, nil
}
