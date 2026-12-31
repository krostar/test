package code

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func Test_ParsePackageAST(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		pkgs, err := ParsePackageAST(t.Context(), "./testdata/ok")
		if err != nil {
			t.Fatalf("unable to parse package: %v", err)
		}

		if len(pkgs) == 0 {
			t.Fatal("expected at least one package")
		}

		pkg, exists := pkgs["github.com/krostar/test/internal/code/testdata/ok"]
		if pkg == nil || !exists {
			t.Fatal("package testdata not found")
		}

		if pkg.Name != "ok" {
			t.Fatalf("package name mismatch: expected %q, found %q", "ok", pkg.Name)
		}

		if len(pkg.Syntax) != 2 {
			t.Fatalf("expected the package to contain its test file, found %d file(s)", len(pkg.Syntax))
		}

		if pkg.TypesInfo == nil {
			t.Fatal("TypesInfo should not be nil")
		}

		if pkg.TypesInfo.Defs == nil {
			t.Fatal("TypesInfo.Defs should not be nil")
		}

		if pkg.TypesInfo.Uses == nil {
			t.Fatal("TypesInfo.Uses should not be nil")
		}
	})

	t.Run("ok from another working directory", func(t *testing.T) {
		pkgDir, err := filepath.Abs("./testdata/ok")
		if err != nil {
			t.Fatalf("unable to get the absolute path of the package: %v", err)
		}

		t.Chdir(t.TempDir())

		if _, err := ParsePackageAST(t.Context(), pkgDir); err != nil {
			t.Fatalf("unable to parse package: %v", err)
		}
	})

	t.Run("pkg loaded with errors", func(t *testing.T) {
		pkgs, err := ParsePackageAST(t.Context(), "./testdata/404")
		if err == nil || pkgs != nil {
			t.Fatalf("pkgs should be nil && err should be not nil: %v", err)
		}

		if !strings.Contains(err.Error(), "loaded packages contained errors") {
			t.Errorf("unexpected error message %q", err.Error())
		}
	})

	t.Run("pkg not loaded", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		pkgs, err := ParsePackageAST(ctx, "./testdata/404")
		if err == nil || pkgs != nil {
			t.Fatalf("pkgs should be nil && err should be not nil: %v", err)
		}

		if !strings.Contains(err.Error(), "unable to load packages") {
			t.Errorf("unexpected error message %s", err.Error())
		}
	})
}
