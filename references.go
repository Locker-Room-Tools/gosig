package gosig

import (
	"go/ast"
	"go/types"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// Package test variants may contribute the same physical identifier twice.
type sites map[string][]int

func references(root string, pkgs []*packages.Package, m target, docs bool) sites {
	found := sites{}
	for _, p := range pkgs {
		collect := func(id *ast.Ident, obj types.Object, doc *ast.CommentGroup) {
			if obj == nil || obj.Pkg() == nil || obj.Name() != m.name || obj.Pkg().Path() != m.pkg {
				return
			}
			if m.owner == "" {
				if obj.Parent() != obj.Pkg().Scope() {
					return
				}
			} else {
				fn, ok := obj.(*types.Func)
				if !ok {
					return
				}
				recv := fn.Origin().Signature().Recv()
				if recv == nil || types.TypeString(recv.Type(), nil) != m.owner {
					return
				}
			}
			pos := p.Fset.PositionFor(id.Pos(), false)
			path, err := filepath.Rel(root, pos.Filename)
			if err == nil && filepath.IsLocal(path) {
				found[path] = append(found[path], pos.Offset)
				// gopls also renames the leading declaration name in its Go doc comment.
				if docs && doc != nil && strings.HasPrefix(doc.List[0].Text, "// "+m.name+" ") {
					found[path] = append(found[path], p.Fset.PositionFor(doc.Pos(), false).Offset+len("// "))
				}
			}
		}
		for _, file := range p.Syntax {
			for _, decl := range file.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					collect(d.Name, p.TypesInfo.Defs[d.Name], d.Doc)
				case *ast.GenDecl:
					for _, spec := range d.Specs {
						if t, ok := spec.(*ast.TypeSpec); ok {
							doc := t.Doc
							if !d.Lparen.IsValid() {
								doc = d.Doc
							}
							collect(t.Name, p.TypesInfo.Defs[t.Name], doc)
						}
					}
				}
			}
		}
		for id, obj := range p.TypesInfo.Uses {
			collect(id, obj, nil)
		}
	}
	for path, offsets := range found {
		slices.Sort(offsets)
		found[path] = slices.Compact(offsets)
	}
	return found
}
