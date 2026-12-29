package code

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"

	"golang.org/x/tools/go/packages"
)

// Caller identifies the location of a call expression in a caller's source code.
//
// File and Line locate the source line. FuncName is optional: when set, it disambiguates
// multiple calls sharing the same line by selecting the call to the named function (e.g.
// "Assert") rather than the first outermost call found. This matters when the target call
// is nested inside a function literal on the same line, such as t.Run("x", func() { Assert(...) }).
// Leave FuncName empty to accept the first call on the line.
//
// Runtime frames carry no column, so two calls to the same function on one line cannot be
// told apart: the first one is always selected.
type Caller struct {
	File     string
	Line     int
	FuncName string
}

// GetCallerCallExpr retrieves the *ast.CallExpr at the location described by caller.
//
// `pkgs` is a map of package paths to *packages.Package, representing the parsed ASTs.
// `caller` locates the call expression (see Caller).
//
// It returns the *ast.CallExpr, the *ast.File containing the expression, the *packages.Package
// to which the file belongs, and an error if any occurred during the process.
// Returns nil values if the package, file or expression is not found.
func GetCallerCallExpr(pkgs map[string]*packages.Package, caller Caller) (*ast.CallExpr, *ast.File, *packages.Package, error) {
	pkg, file := findCallerPackageAndASTFile(pkgs, caller.File)
	if pkg == nil || file == nil {
		return nil, nil, nil, fmt.Errorf("unable to find ast file and package for %s", caller.File)
	}

	expr, err := getASTCallExprAtLine(pkg.Fset, file, caller.Line, caller.FuncName)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("unable to get call expression: %v", err)
	}

	return expr, file, pkg, nil
}

// findCallerPackageAndASTFile searches the provided map of packages for a specific file.
// It returns the package and file if found, or nil if not.
func findCallerPackageAndASTFile(pkgs map[string]*packages.Package, callerFile string) (*packages.Package, *ast.File) {
	for _, pkg := range pkgs {
		for _, file := range pkg.Syntax {
			if pkg.Fset.Position(file.Pos()).Filename == callerFile {
				return pkg, file
			}
		}
	}

	return nil, nil
}

// getASTCallExprAtLine retrieves the *ast.CallExpr at a specified line within an *ast.File.
//
// `fset` is the *token.FileSet used for position information.
// `file` is the *ast.File to search within.
// `line` is the target line number.
// `funcName` is the function name to match. When non-empty, the call to the named function
// is preferred over the other calls starting on the same line. This handles the case where the
// target call is nested inside a function literal on the same line.
// When no call matches the name (the function is called through an alias, for example
// `assert := test.Assert`), the first call of the line is returned instead.
//
// Returns the *ast.CallExpr if found on the specified line, an error otherwise.
func getASTCallExprAtLine(fset *token.FileSet, file *ast.File, line int, funcName string) (*ast.CallExpr, error) {
	callExprFuncName := func(call *ast.CallExpr) string {
		switch fun := call.Fun.(type) {
		case *ast.Ident:
			return fun.Name
		case *ast.SelectorExpr:
			return fun.Sel.Name
		default:
			return ""
		}
	}

	var first *ast.CallExpr

	for node := range ast.Preorder(file) {
		call, ok := node.(*ast.CallExpr)
		if !ok || fset.Position(call.Pos()).Line != line {
			continue
		}

		if funcName == "" || callExprFuncName(call) == funcName {
			return call, nil
		}

		if first == nil {
			first = call
		}
	}

	if first == nil {
		return nil, errors.New("no call expression starts on that line")
	}

	return first, nil
}
