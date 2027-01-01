package gosig_test

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/Locker-Room-Tools/gosig"
)

func TestAppend(t *testing.T) {
	const decl = "package store\ntype Engine struct{}\nfunc (*Engine) Prepare(feed string) {}\n"
	const prod = "package app\nimport s \"example.test/store\"\nfunc run(e *s.Engine, build bool){ e.Prepare(\"x\") }\n"
	const tests = "//go:build integration\n\npackage store\nfunc check(e *Engine){\n e.Prepare(\"a\")\n e.Prepare(\"b\")\n e.Prepare(\"c\")\n}\n"
	files := gosig.Files{"go.mod": []byte("module example.test/store\ngo 1.26\n"), "engine.go": []byte(decl), "app/main.go": []byte(prod), "load_test.go": []byte(tests)}
	original := gosig.Files{}
	for path, data := range files {
		original[path] = bytes.Clone(data)
	}
	defer func() {
		if !maps.EqualFunc(original, files, bytes.Equal) {
			t.Fatal("input changed")
		}
	}()
	req := gosig.AppendParameter{File: "engine.go", Symbol: "*Engine.Prepare(string)", Name: "build", Type: "bool"}
	one := 1
	req.Position = &one
	arg := "false"
	req.Argument = &arg
	c, err := gosig.Append(t.Context(), files, req)
	if err != nil {
		t.Fatal(err)
	}
	expected := []gosig.Change{
		{"app/main.go", []byte("package app\nimport s \"example.test/store\"\nfunc run(e *s.Engine, build bool){ e.Prepare(\"x\", false) }\n"), 1},
		{"engine.go", []byte("package store\ntype Engine struct{}\nfunc (*Engine) Prepare(feed string, build bool) {}\n"), 1},
		{"load_test.go", []byte("//go:build integration\n\npackage store\nfunc check(e *Engine){\n e.Prepare(\"a\", false)\n e.Prepare(\"b\", false)\n e.Prepare(\"c\", false)\n}\n"), 3},
	}
	equal := func(a, b gosig.Change) bool {
		return a.Path == b.Path && a.Edits == b.Edits && bytes.Equal(a.Data, b.Data)
	}
	if !slices.EqualFunc(c.Changes, expected, equal) || len(c.Diagnostics) != 0 {
		t.Fatal(c)
	}
	req.Argument = nil
	c, err = gosig.Append(t.Context(), files, req)
	if err != nil || !slices.EqualFunc(c.Changes, expected[1:2], equal) {
		t.Fatal(err, c)
	}
	want := []gosig.Diagnostic{}
	for _, site := range []struct {
		path      string
		line, col int
	}{{"app/main.go", 3, 38}, {"load_test.go", 5, 4}, {"load_test.go", 6, 4}, {"load_test.go", 7, 4}} {
		want = append(want, gosig.Diagnostic{Path: site.path, Line: site.line, Column: site.col, Code: "missing_argument", Message: "Missing argument for 'build'"})
	}
	if !slices.Equal(c.Diagnostics, want) {
		t.Fatalf("sites: %+v", c.Diagnostics)
	}
	for _, test := range []struct {
		arg    string
		pos    int
		reason gosig.Refusal
	}{
		{"build", 1, "signature_conflict"}, {"false", 0, "unsupported"}, {"", 1, "invalid_argument"}, {"false, true", 1, "signature_conflict"},
	} {
		req.Argument = &test.arg
		req.Position = &test.pos
		got, err := gosig.Append(t.Context(), files, req)
		if !errors.Is(err, test.reason) || len(got.Changes)+len(got.Diagnostics) != 0 {
			t.Fatal(test, err, got)
		}
	}
}

func TestCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got, err := gosig.Append(ctx, nil, gosig.AppendParameter{Name: "build", Type: "bool"})
	if !errors.Is(err, context.Canceled) || len(got.Changes)+len(got.Diagnostics) != 0 {
		t.Fatal(got, err)
	}
}
