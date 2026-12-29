// Package internal holds what is shared by the packages of the module.
package internal

import (
	"context"
)

// TestingT is an interface for testing types.
// It mimics the standard library's *testing.T.
// It is placed here to avoid imports cycles: the root package and the double package
// both expose it, and the tests of the former rely on the latter.
type TestingT interface {
	Helper()
	Cleanup(f func())

	Fail()
	FailNow()

	Log(args ...any)
	Logf(format string, args ...any)

	Context() context.Context
}
