package usetesting

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strconv"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/inspector"
)

const cleanupName = "Cleanup"

// cleanupFuncs holds the functions passed to Cleanup on testing.T, testing.B, or testing.TB.
// The test context is canceled before those functions run,
// so they must not use t.Context() and may use context.Background().
type cleanupFuncs struct {
	lits  map[*ast.FuncLit]bool
	decls map[*ast.FuncDecl]bool
}

// findCleanupFuncs finds the callbacks passed to Cleanup:
// function literals, named functions, method values,
// and local variables assigned a function literal.
func findCleanupFuncs(pass *analysis.Pass, insp *inspector.Inspector) *cleanupFuncs {
	cf := &cleanupFuncs{
		lits:  map[*ast.FuncLit]bool{},
		decls: map[*ast.FuncDecl]bool{},
	}

	funcs := map[*types.Func]bool{}
	vars := map[types.Object]bool{}

	insp.Preorder([]ast.Node{(*ast.CallExpr)(nil)}, func(n ast.Node) {
		ce, ok := n.(*ast.CallExpr)
		if !ok || len(ce.Args) != 1 || testingMethodCall(pass, ce, cleanupName) == nil {
			return
		}

		var ident *ast.Ident

		switch arg := ast.Unparen(ce.Args[0]).(type) {
		case *ast.FuncLit:
			cf.lits[arg] = true
			return

		case *ast.Ident:
			ident = arg

		case *ast.SelectorExpr: // pkg.Func or method value.
			ident = arg.Sel

		default:
			return
		}

		switch obj := pass.TypesInfo.ObjectOf(ident).(type) {
		case *types.Func:
			funcs[obj.Origin()] = true
		case *types.Var:
			vars[obj] = true
		}
	})

	if len(funcs) == 0 && len(vars) == 0 {
		return cf
	}

	nodeFilter := []ast.Node{
		(*ast.FuncDecl)(nil),
		(*ast.AssignStmt)(nil),
		(*ast.ValueSpec)(nil),
	}

	insp.Preorder(nodeFilter, func(n ast.Node) {
		switch v := n.(type) {
		case *ast.FuncDecl:
			if obj, ok := pass.TypesInfo.Defs[v.Name].(*types.Func); ok && funcs[obj] && v.Body != nil {
				cf.decls[v] = true
			}

		case *ast.AssignStmt:
			cf.addVarLits(pass, vars, v.Lhs, v.Rhs)

		case *ast.ValueSpec:
			lhs := make([]ast.Expr, len(v.Names))
			for i, name := range v.Names {
				lhs[i] = name
			}

			cf.addVarLits(pass, vars, lhs, v.Values)
		}
	})

	return cf
}

func (cf *cleanupFuncs) addVarLits(pass *analysis.Pass, vars map[types.Object]bool, lhs, rhs []ast.Expr) {
	if len(lhs) != len(rhs) {
		return
	}

	for i, l := range lhs {
		ident, ok := l.(*ast.Ident)
		if !ok || !vars[pass.TypesInfo.ObjectOf(ident)] {
			continue
		}

		if lit, ok := ast.Unparen(rhs[i]).(*ast.FuncLit); ok {
			cf.lits[lit] = true
		}
	}
}

// testingMethodCall returns the selector of the call if it is a call to the method `name` of a type from the testing package.
func testingMethodCall(pass *analysis.Pass, ce *ast.CallExpr, name string) *ast.SelectorExpr {
	se, ok := ast.Unparen(ce.Fun).(*ast.SelectorExpr)
	if !ok || se.Sel.Name != name {
		return nil
	}

	fn, ok := pass.TypesInfo.ObjectOf(se.Sel).(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != testingPkgName || fn.Signature().Recv() == nil {
		return nil
	}

	return se
}

// reportCleanupContext reports `t.Context()` inside a Cleanup function:
// the context is already canceled when the Cleanup functions run.
func reportCleanupContext(pass *analysis.Pass, ce *ast.CallExpr) bool {
	if len(ce.Args) != 0 {
		return false
	}

	se := testingMethodCall(pass, ce, contextName)
	if se == nil {
		return false
	}

	diagnostic := analysis.Diagnostic{
		Pos: ce.Pos(),
		End: ce.End(),
		Message: fmt.Sprintf("%s.%s() is canceled before Cleanup functions run: use %s.%s() instead",
			types.ExprString(se.X), contextName, contextPkgName, backgroundName,
		),
	}

	if file := fileOf(pass, ce.Pos()); file != nil {
		name, edits := contextImport(file)

		newText := name + "." + backgroundName + "()"
		if name == "." {
			newText = backgroundName + "()"
		}

		diagnostic.SuggestedFixes = []analysis.SuggestedFix{{
			Message: "Replace with " + contextPkgName + "." + backgroundName + "()",
			TextEdits: append(edits, analysis.TextEdit{
				Pos:     ce.Pos(),
				End:     ce.End(),
				NewText: []byte(newText),
			}),
		}}
	}

	pass.Report(diagnostic)

	return true
}

func fileOf(pass *analysis.Pass, pos token.Pos) *ast.File {
	for _, f := range pass.Files {
		if f.FileStart <= pos && pos < f.FileEnd {
			return f
		}
	}

	return nil
}

// contextImport returns the name of the context package inside the file,
// and the edits to add the import when it is missing.
func contextImport(file *ast.File) (string, []analysis.TextEdit) {
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil || path != contextPkgName {
			continue
		}

		if imp.Name == nil {
			return contextPkgName, nil
		}

		if imp.Name.Name != "_" {
			return imp.Name.Name, nil
		}
	}

	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT {
			continue
		}

		if gd.Lparen.IsValid() {
			return contextPkgName, []analysis.TextEdit{{
				Pos:     gd.Lparen + 1,
				End:     gd.Lparen + 1,
				NewText: []byte("\n\t" + strconv.Quote(contextPkgName)),
			}}
		}

		return contextPkgName, []analysis.TextEdit{{
			Pos:     gd.Pos(),
			End:     gd.Pos(),
			NewText: []byte("import " + strconv.Quote(contextPkgName) + "\n"),
		}}
	}

	return contextPkgName, []analysis.TextEdit{{
		Pos:     file.Name.End(),
		End:     file.Name.End(),
		NewText: []byte("\n\nimport " + strconv.Quote(contextPkgName)),
	}}
}
