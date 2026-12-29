package code

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/tools/go/packages"
)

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
		Logf:    func(string, ...any) {},
		Mode:    packages.NeedCompiledGoFiles | packages.NeedName | packages.NeedSyntax | packages.NeedTypesInfo,
		Tests:   true,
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
