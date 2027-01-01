package gosig

import (
	"bytes"
	"context"
	"go/format"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
)

func compute(ctx context.Context, before Files, r request) ([]Change, []Diagnostic, string) {
	tools := []string{"go"}
	if r.append == nil {
		tools = append(tools, "gopls")
	}
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			return nil, nil, "missing_go_tools"
		}
	}
	dir, err := os.MkdirTemp("", "gosig-")
	if err != nil {
		return nil, nil, "engine_failed"
	}
	defer os.RemoveAll(dir)
	base, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, nil, "engine_failed"
	}
	root := filepath.Join(base, "default")
	if why := stage(ctx, root, before); why != "" {
		return nil, nil, why
	}

	target, builds, why := inspect(ctx, root, before, r)
	if why != "" {
		return nil, nil, why
	}
	if r.append != nil {
		return addParameter(ctx, root, before, r, target, builds)
	}
	// Each gopls invocation must see the original snapshot, including shared files.
	merged := make(map[string]Change)
	for _, b := range builds {
		if b.integration {
			root = filepath.Join(base, "integration")
			if why := stage(ctx, root, before); why != "" {
				return nil, nil, why
			}
		}
		edits, why := b.rename(ctx, root, before, r, target)
		if why != "" {
			return nil, nil, why
		}
		for _, c := range edits {
			if old, ok := merged[c.Path]; ok && !bytes.Equal(old.Data, c.Data) {
				return nil, nil, "rename_conflict"
			}
			merged[c.Path] = c
		}
	}
	for path, c := range merged {
		// Format only verified edits in previously clean files.
		original := before[c.Path]
		if clean, err := format.Source(original); err == nil && bytes.Equal(original, clean) {
			formatted, err := format.Source(c.Data)
			if err != nil {
				return nil, nil, "engine_failed"
			}
			c.Data = formatted
		}
		merged[path] = c
	}
	return ordered(merged), nil, ""
}

func ordered(merged map[string]Change) []Change {
	paths := slices.Sorted(maps.Keys(merged))
	changes := make([]Change, 0, len(paths))
	for _, path := range paths {
		c := merged[path]
		changes = append(changes, c)
	}
	return changes
}
