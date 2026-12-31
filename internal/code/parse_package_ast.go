package code

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/tools/go/packages"
)

// _initialWorkingDirectory is the working directory of the program when it started.
// Without it (on error), the current working directory is used.
//
//nolint:gochecknoglobals,errcheck // the working directory may change, the initial one can only be known at start
var _initialWorkingDirectory, _ = os.Getwd()

// ParsePackageAST parses and loads the AST for a given package directory.
//
// `ctx` is the context for the operation, allowing cancellation.
// `pkgDir` is the directory of the package to parse.
//
// It returns a map of package paths to *packages.Package, and an error if the parsing fails
// or if any of the loaded packages contains errors.
func ParsePackageAST(ctx context.Context, pkgDir string) (map[string]*packages.Package, error) {
	// https://github.com/golang/go/issues/27556#issuecomment-419468978
	pkgs, err := packages.Load(&packages.Config{
		Context: ctx,
		// packages are loaded from the module of the tests, which is where they start: the
		// working directory may have changed since (t.Chdir), and may not be in a module anymore
		Dir:   _initialWorkingDirectory,
		Logf:  func(string, ...any) {},
		Mode:  packages.NeedCompiledGoFiles | packages.NeedName | packages.NeedSyntax | packages.NeedTypesInfo,
		Tests: true,
	}, pkgDir)
	if err != nil {
		return nil, fmt.Errorf("unable to load packages: %w", err)
	}

	{ // check loaded package for errors
		var errs []error
		for _, pkg := range pkgs {
			for _, err := range pkg.Errors {
				errs = append(errs, err)
			}
		}

		if len(errs) > 0 {
			return nil, fmt.Errorf("loaded packages contained errors: %v", errors.Join(errs...))
		}
	}

	// allows to easily find a package based on its path
	pkgPathToPkg := make(map[string]*packages.Package)

	packages.Visit(pkgs, func(pkg *packages.Package) bool {
		// as tests are loaded, a package and its test variant (the same package, compiled
		// with its _test.go files) share the same path: keep the one with the most files,
		// as it is the only one able to resolve calls made from test files.
		if known, exists := pkgPathToPkg[pkg.PkgPath]; exists && len(known.Syntax) >= len(pkg.Syntax) {
			return true
		}

		pkgPathToPkg[pkg.PkgPath] = pkg

		if pkgPathWithoutVendor, havePrefix := strings.CutPrefix(pkg.PkgPath, "vendor/"); havePrefix {
			pkgPathToPkg[pkgPathWithoutVendor] = pkg
		}

		return true
	}, nil)

	return pkgPathToPkg, nil
}
