package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Locker-Room-Tools/gosig"
)

func TestCommand(t *testing.T) {
	dir := t.TempDir()
	const source = "package store\nfunc Get(id int) {}\nfunc use() { Get(1) }\n"
	files := gosig.Files{"go.mod": []byte("module example.org/store\ngo 1.26\n"), "store.go": []byte(source)}
	for path, data := range files {
		if err := os.WriteFile(filepath.Join(dir, path), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"append-parameter", "--root", dir, "--file", "store.go", "--symbol", "Get(int)", "--name", "refresh", "--type", "bool"}
	var out, status bytes.Buffer
	for _, arg := range []string{"", "false"} {
		p := gosig.AppendParameter{File: "store.go", Symbol: "Get(int)", Name: "refresh", Type: "bool"}
		argv := args
		if arg != "" {
			p.Argument = &arg
			argv = append(args, "--argument="+arg)
		}
		want, err := gosig.Append(t.Context(), files, p)
		if err != nil {
			t.Fatal(err)
		}
		var got gosig.Candidate
		out.Reset()
		if run(t.Context(), argv, &out, &status) != 0 || status.Len() != 0 || json.Unmarshal(out.Bytes(), &got) != nil || !reflect.DeepEqual(got, want) {
			t.Fatal(status.String(), out.String(), want)
		}
	}
	check := func(args []string, reason string) {
		t.Helper()
		out.Reset()
		status.Reset()
		code := run(t.Context(), args, &out, &status)
		if code != 1 || out.Len() != 0 || status.String() != `{"reason":"`+reason+`"}`+"\n" {
			t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), status.String())
		}
	}
	check([]string{"rename"}, "invalid_argument")
	check(append(args, "--argument", "secretValue"), "signature_conflict")
	for _, extra := range [][]string{{"--argument", ""}, {"--argument", "  "}, {"--argument=false", "--argument", "true"}, {"--write"}, {"secretValue"}, {"--argument"}} {
		check(append(args, extra...), "invalid_argument")
	}
	for i := 1; i < len(args); i += 2 {
		check(append(args, args[i:i+2]...), "invalid_argument")
		bad := append([]string{}, args...)
		bad[i+1] = ""
		check(bad, "invalid_argument")
	}
	for _, file := range []string{"../store.go", "/store.go", `..\store.go`, "./store.go"} {
		bad := append([]string{}, args...)
		bad[4] = file
		check(bad, "invalid_argument")
	}
	if got, err := os.ReadFile(filepath.Join(dir, "store.go")); err != nil || string(got) != source {
		t.Fatal("input changed", err)
	}
	if err := os.Symlink(filepath.Join(dir, "store.go"), filepath.Join(dir, "link.go")); err != nil {
		t.Skip(err)
	}
	check(args, "unsupported_go_layout")
}
