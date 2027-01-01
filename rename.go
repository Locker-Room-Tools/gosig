package gosig

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
)

func (b build) rename(ctx context.Context, root string, before Files, r request, target target) ([]Change, string) {
	want := b.want
	pos := fmt.Sprintf("%s:#%d", filepath.Join(root, r.File), target.offset)
	cmd := exec.CommandContext(ctx, "gopls", "rename", "-w", pos, r.NewName)
	cmd.Dir, cmd.Env = root, environment(b.integration)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if bytes.Contains(out, []byte("conflict")) {
			return nil, "rename_conflict"
		}
		return nil, "engine_failed"
	}
	changes, why := verify(root, before, want, target.name, r.NewName)
	if why != "" {
		return nil, why
	}
	after, why := load(ctx, root, b.integration)
	if why != "" {
		return nil, "rename_conflict"
	}
	target.name = r.NewName
	if !maps.EqualFunc(want, references(root, after, target, true), slices.Equal[[]int]) {
		return nil, "rename_conflict"
	}
	return changes, ""
}

// Compare exact bytes, then translate the verified offsets for the second type check.
func verify(root string, before Files, want sites, old, name string) ([]Change, string) {
	// Do not type-check a tree augmented with unreviewed sources or metadata.
	if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || !d.Type().IsRegular() || before[rel] == nil {
			return fs.ErrInvalid
		}
		return nil
	}); err != nil {
		return nil, "rename_conflict"
	}
	var changes []Change
	for _, path := range slices.Sorted(maps.Keys(before)) {
		data := before[path]
		if data == nil {
			continue
		}
		got, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			return nil, "engine_failed"
		}
		offsets := want[path]
		if len(offsets) == 0 {
			if !bytes.Equal(data, got) {
				return nil, "rename_conflict"
			}
			continue
		}
		var expected bytes.Buffer
		prev := 0
		for i, offset := range offsets {
			if offset < prev || offset+len(old) > len(data) || string(data[offset:offset+len(old)]) != old {
				return nil, "engine_failed"
			}
			expected.Write(data[prev:offset])
			offsets[i] = expected.Len()
			expected.WriteString(name)
			prev = offset + len(old)
		}
		expected.Write(data[prev:])
		if !bytes.Equal(expected.Bytes(), got) {
			return nil, "rename_conflict"
		}
		changes = append(changes, Change{Path: path, Data: got, Edits: len(offsets)})
	}
	return changes, ""
}
