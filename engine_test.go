package gosig

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestVerifyOnlyTypedSites(t *testing.T) {
	before := Files{"a.go": []byte("Get Get")}
	for _, tc := range []struct {
		data  string
		extra bool
		why   string
	}{
		{"Read Get", false, ""}, {"Read Read", false, "rename_conflict"}, {"Get Get", false, "rename_conflict"}, {"Read Get", true, "rename_conflict"},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte(tc.data), 0600); err != nil {
			t.Fatal(err)
		}
		if tc.extra {
			if err := os.WriteFile(filepath.Join(dir, "extra.go"), nil, 0600); err != nil {
				t.Fatal(err)
			}
		}
		_, why := verify(dir, before, sites{"a.go": {0}}, "Get", "Read")
		if why != tc.why {
			t.Fatal(tc, why)
		}
	}
}

func TestRenameWithGopls(t *testing.T) {
	if _, err := exec.LookPath("gopls"); err != nil {
		t.Skip("requires gopls")
	}
	files := Files{
		"go.mod": []byte("module example.test/m\ngo 1.26\n"),
		"a.go":   []byte("package m\nfunc Get() {}\nfunc use() { Get() }\n"),
	}
	c, err := Rename(t.Context(), files, "a.go", "Get()", "Fetch")
	if err != nil || len(c.Changes) != 1 || c.Changes[0].Edits != 2 || string(c.Changes[0].Data) != "package m\nfunc Fetch() {}\nfunc use() { Fetch() }\n" {
		t.Fatal(err, c)
	}
}
