// Package gosig computes type-checked Go refactorings without modifying the input.
//
// Pass a complete, trusted module as [Files]. Select a declaration by relative
// file path and signature, such as Get(int) or *Store.Get(int). [Rename] also
// accepts a defined type selector such as "type Store".
//
// [Append] and [Rename] run local Go tools on temporary copies. Dependencies
// must be cached. Analysis covers the default build and the integration tag
// when declared. Rename also requires gopls on PATH.
//
// Inspect [Candidate.Diagnostics] before using the replacement files. Callers
// own freshness checks, persistence and recovery. Errors return no edits.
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
	File     string  // Module-relative path to the declaration.
	Symbol   string  // Original signature, including the receiver for a method.
	Name     string  // New parameter name.
	Type     string  // Go type as written in the declaring file.
	Argument *string // One Go expression for every direct call, or nil.
	Position *int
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
// Use errors.Is(err, gosig.Refusal("unsupported")) to test a specific reason.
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
