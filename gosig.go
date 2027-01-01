// Package gosig computes Go refactoring candidates on private copies of a trusted module.
package gosig

import (
	"context"
	"io/fs"
	"strings"
)

// Files is a complete module snapshot keyed by slash-separated relative paths.
// Supply regular files only, including go.mod. Keep inputs immutable during a call.
type Files map[string][]byte

// AppendParameter adds a required parameter to a function or method.
// Omit Argument to leave calls unchanged and report their locations.
// If Position is supplied it must equal the current arity.
type AppendParameter struct {
	File, Symbol string
	Name, Type   string
	Argument     *string
	Position     *int
}

// Change contains the full replacement bytes and number of edits in one file.
type Change struct {
	Path  string
	Data  []byte
	Edits int
}

// Diagnostic points to an original source identifier, with one-based lines and byte columns.
type Diagnostic struct {
	Path, Code, Message string
	Line, Column        int
}

// Candidate contains path-sorted changes. A successful candidate with
// missing_argument diagnostics requires follow-up edits before it builds.
type Candidate struct {
	Changes     []Change
	Diagnostics []Diagnostic
}

// Refusal is a machine-readable reason for returning no candidate.
type Refusal string

func (r Refusal) Error() string { return string(r) }

type request struct {
	File, Symbol, NewName string
	append                *AppendParameter
}

// Append checks the new declaration and its direct callers without invoking gopls.
func Append(ctx context.Context, files Files, param AppendParameter) (Candidate, error) {
	if param.Name == "" || param.Type == "" || param.Argument != nil && strings.TrimSpace(*param.Argument) == "" {
		return Candidate{}, Refusal("invalid_argument")
	}
	return run(ctx, files, request{File: param.File, Symbol: param.Symbol, append: &param})
}

// Rename computes a gopls rename and checks reference identity in each selected build.
func Rename(ctx context.Context, files Files, file, symbol, newName string) (Candidate, error) {
	if newName == "" {
		return Candidate{}, Refusal("invalid_name")
	}
	return run(ctx, files, request{File: file, Symbol: symbol, NewName: newName})
}

func run(ctx context.Context, files Files, req request) (Candidate, error) {
	if err := ctx.Err(); err != nil {
		return Candidate{}, err
	}
	if !fs.ValidPath(req.File) || !strings.HasSuffix(req.File, ".go") || req.Symbol == "" {
		return Candidate{}, Refusal("invalid_argument")
	}
	changes, diag, reason := compute(ctx, files, req)
	if err := ctx.Err(); err != nil {
		return Candidate{}, err
	}
	if reason != "" {
		if req.append != nil && reason == "rename_conflict" {
			reason = "signature_conflict"
		}
		return Candidate{}, Refusal(reason)
	}
	return Candidate{Changes: changes, Diagnostics: diag}, nil
}
