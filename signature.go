package gosig

import (
	"bytes"
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

type insertion struct {
	offset int
	text   string
}

// Parse one complete fragment. A trailing comment could consume the original closing token.
func fragment(text string) bool {
	x, err := parser.ParseExpr(text)
	return err == nil && x.Pos() == 1 && int(x.End()) == len(text)+1
}

func addParameter(ctx context.Context, root string, before Files, r request, m target, builds []build) ([]Change, []Diagnostic, string) {
	edit := r.append
	var argument string
	if edit.Argument != nil {
		argument = *edit.Argument
	}
	if !token.IsIdentifier(edit.Name) || edit.Name == "_" || !fragment(edit.Type) || (argument != "" && !fragment(argument)) {
		return nil, nil, "rename_conflict"
	}
	// inspect already established identical reference offsets for shared files.
	all := sites{}
	for _, b := range builds {
		maps.Copy(all, b.want)
	}
	if argument != "" && len(all) == 1 && len(all[r.File]) == 1 {
		// No caller scope exists in which to validate an explicit expression.
		return nil, nil, "rename_conflict"
	}
	paths := slices.Sorted(maps.Keys(all))
	// Resolve the parameter list before checking call arity in other files.
	paths[0], paths[slices.Index(paths, r.File)] = r.File, paths[0]
	changes := map[string]Change{}
	arity := -1
	var diagnostics []Diagnostic
	missing := sites{}
	for _, path := range paths {
		src := before[path]
		fs := token.NewFileSet()
		file, err := parser.ParseFile(fs, path, src, parser.ParseComments)
		if err != nil || ast.IsGenerated(file) {
			return nil, nil, "unsupported"
		}
		offset := func(pos token.Pos) int { return fs.PositionFor(pos, false).Offset }
		var adds []insertion
		if path == r.File {
			for _, node := range file.Decls {
				d, ok := node.(*ast.FuncDecl)
				if !ok || offset(d.Name.Pos()) != m.offset {
					continue
				}
				if d.Body == nil || d.Type.TypeParams != nil {
					return nil, nil, "unsupported"
				}
				params := d.Type.Params
				arity = params.NumFields()
				if edit.Position != nil && *edit.Position != arity {
					return nil, nil, "unsupported"
				}
				point := offset(params.Opening) + 1
				text := edit.Name + " " + edit.Type
				if arity > 0 {
					last := params.List[len(params.List)-1]
					if _, variadic := last.Type.(*ast.Ellipsis); variadic || len(last.Names) == 0 {
						return nil, nil, "unsupported"
					}
					point = offset(last.End())
					text = ", " + text
				}
				// A new parameter can silently shadow a previously captured name.
				capture := false
				ast.Inspect(d.Body, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok && id.Name == edit.Name {
						capture = true
					}
					return !capture
				})
				if capture {
					return nil, nil, "rename_conflict"
				}
				adds = append(adds, insertion{point, text})
			}
			if arity < 0 {
				return nil, nil, "unsupported"
			}
		}
		matched := len(adds)
		ast.Inspect(file, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok || len(c.Args) != arity {
				return true
			}
			var id *ast.Ident
			switch f := ast.Unparen(c.Fun).(type) {
			case *ast.Ident:
				id = f
			case *ast.SelectorExpr:
				id = f.Sel
			default:
				return true
			}
			if _, ok := slices.BinarySearch(all[path], offset(id.Pos())); !ok {
				return true
			}
			matched++
			if argument == "" {
				at := fs.PositionFor(id.Pos(), false)
				diagnostics = append(diagnostics, Diagnostic{Path: path, Line: at.Line, Column: at.Column, Code: "missing_argument", Message: "Missing argument for '" + edit.Name + "'"})
				end := offset(c.Rparen)
				if len(adds) > 0 && adds[0].offset <= end {
					end += len(adds[0].text)
				}
				missing[path] = append(missing[path], end)
				return true
			}
			point := offset(c.Lparen) + 1
			text := argument
			if len(c.Args) > 0 {
				point = offset(c.Args[len(c.Args)-1].End())
				text = ", " + text
			}
			adds = append(adds, insertion{point, text})
			return true
		})
		// A method value or another indirect reference has no safe argument slot.
		if matched != len(all[path]) {
			return nil, nil, "unsupported"
		}
		if len(adds) == 0 {
			continue
		}
		slices.SortFunc(adds, func(a, b insertion) int { return a.offset - b.offset })
		var out bytes.Buffer
		prev := 0
		for _, add := range adds {
			out.Write(src[prev:add.offset])
			out.WriteString(add.text)
			prev = add.offset
		}
		out.Write(src[prev:])
		changes[path] = Change{Path: path, Data: out.Bytes(), Edits: len(adds)}
		if err := os.WriteFile(filepath.Join(root, path), out.Bytes(), 0600); err != nil {
			return nil, nil, "engine_failed"
		}
		for _, b := range builds {
			shift, next := 0, 0
			for i, old := range b.want[path] {
				for next < len(adds) && adds[next].offset <= old {
					shift += len(adds[next].text)
					next++
				}
				b.want[path][i] += shift
			}
		}
	}
	mode := packages.LoadSyntax
	// Avoid duplicate compiler summaries from export data when callers intentionally fail.
	if len(missing) > 0 {
		mode = packages.LoadAllSyntax
	}
	for _, b := range builds {
		pkgs, why := readPackages(ctx, root, b.integration, mode)
		if why == "" && !onlyMissingArguments(root, pkgs, b.want, missing) {
			return nil, nil, "rename_conflict"
		}
		if why != "" || !maps.EqualFunc(b.want, references(root, pkgs, m, false), slices.Equal[[]int]) {
			return nil, nil, "rename_conflict"
		}
	}
	return ordered(changes), diagnostics, ""
}

// A missing argument is acceptable only at a known call's closing parenthesis.
// Test variants may report the same physical error more than once.
func onlyMissingArguments(root string, pkgs []*packages.Package, want, missing sites) bool {
	expected := map[string]map[int]bool{}
	for path := range want {
		for _, offset := range missing[path] {
			if expected[path] == nil {
				expected[path] = map[int]bool{}
			}
			expected[path][offset] = false
		}
	}
	for _, p := range pkgs {
		if len(p.Errors) != len(p.TypeErrors) || (len(expected) == 0 && p.IllTyped) {
			return false
		}
		for _, err := range p.TypeErrors {
			pos := p.Fset.PositionFor(err.Pos, false)
			path, why := filepath.Rel(root, pos.Filename)
			if _, ok := expected[path][pos.Offset]; why != nil || !ok || !strings.HasPrefix(err.Msg, "not enough arguments in call to ") {
				return false
			}
			expected[path][pos.Offset] = true
		}
	}
	for _, file := range expected {
		for _, seen := range file {
			if !seen {
				return false
			}
		}
	}
	return true
}
