// Package check provides checks to use with test.Assert and test.Require.
//
// A check is a function returning a testing type, the result of the check, and a message
// describing that result, which are the parameters assertions expect:
//
//	test.Assert(check.Compare(t, got, want))
//
// Writing custom checks only requires to return the same three values.
package check

import (
	"context"
	"errors"
	"fmt"
	"time"

	gocmp "github.com/google/go-cmp/cmp"

	"github.com/krostar/test"
)

// Compare checks if two values are equal using go-cmp.
// When they differ, the reported diff describes how to go from `got` (lines prefixed
// with -) to `want` (lines prefixed with +).
//
// As go-cmp does, it panics when values contain unexported fields that the provided options
// do not handle (see cmp.AllowUnexported, cmpopts.IgnoreUnexported, cmpopts.EquateComparable, ...).
//
// This is usually used like test.Assert(check.Compare(t, got, want)).
func Compare[T any](t test.TestingT, got, want T, gocmpOpts ...gocmp.Option) (test.TestingT, bool, string) {
	if diff := gocmp.Diff(got, want, gocmpOpts...); diff != "" {
		return t, false, "comparison differs (-got +want): \n" + diff
	}
	return t, true, "no differences"
}

// Eventually repeatedly executes a check function until it succeeds or the context expires.
//
// The check function is executed right away, then again `timeBetweenAttempts` after each
// failed attempt, until one of the following occurs:
//   - The check function returns nil (success)
//   - The provided context is canceled or times out (failure)
//
// The check function is always executed at least once, and receives the provided context.
// The context is the only way to bound the check: make sure it ends at some point,
// like t.Context() does when the test completes, or use context.WithTimeout.
//
// This is typically used for asynchronous tests that may take time to reach the desired state.
//
// Example:
//
//	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
//	defer cancel()
//
//	test.Assert(check.Eventually(ctx, t, func(ctx context.Context) error {
//		// ...
//	}, time.Millisecond*100))
func Eventually(ctx context.Context, t test.TestingT, check func(context.Context) error, timeBetweenAttempts time.Duration) (test.TestingT, bool, string) {
	startedAt := time.Now()

	var previousErr, lastErr error

	for attempts := 1; ; attempts++ {
		err := check(ctx)
		if err == nil {
			return t, true, fmt.Sprintf("check passed in %s after %d attempt(s)", time.Since(startedAt), attempts)
		}

		previousErr, lastErr = lastErr, err

		select {
		case <-ctx.Done():
			return t, false, fmt.Sprintf(
				"check did not pass in %s after %d attempt(s) and now context is expired, last errors: %v",
				time.Since(startedAt), attempts, errors.Join(previousErr, lastErr),
			)
		case <-time.After(timeBetweenAttempts):
		}
	}
}

// Not inverts the result of a boolean test check.
//
// This function is typically used with other check functions to negate their results:
// their pass/fail result is inverted, and their message is completed to mention it.
//
// Example:
//
//	test.Assert(check.Not(check.Panics(t, func() { /* code that should not panic */ }, nil)))
func Not(t test.TestingT, result bool, msgAndArgs ...any) (test.TestingT, bool, string) {
	t.Helper()

	if len(msgAndArgs) > 0 && msgAndArgs[0] == "" {
		msgAndArgs = msgAndArgs[1:]
	}

	var msg string
	if len(msgAndArgs) > 0 {
		if str, ok := msgAndArgs[0].(string); ok {
			if len(msgAndArgs) > 1 {
				str = fmt.Sprintf(str, msgAndArgs[1:]...)
			}

			msg = str + "; and the result was inverted"
		} else {
			msg = "NOT " + fmt.Sprint(msgAndArgs...)
		}
	}

	return t, !result, msg
}

// Panics checks if a function panics.
// The `f` argument is the function to be tested for panic, `assertReason` is an optional function that can be used to assert on the recovered panic value.
// If `f` panics, and `assertReason` is provided and returns an error, Panics will return false and the error message.
// This is usually used like test.Assert(check.Panics(t, func(){panic("boom")}, nil)).
//
// Only panics of the calling goroutine are caught: a panic in a goroutine started by `f` still crashes the test.
func Panics(t test.TestingT, f func(), assertReason func(reason any) error) (tt test.TestingT, result bool, msg string) { //nolint:nonamedreturns // by design of how panics works named return are required
	if f == nil {
		return t, false, "function to test for panic must not be nil"
	}

	tt = t

	defer func() {
		reason := recover()

		if reason == nil {
			msg = "expected function to panic"
			return
		}

		if assertReason != nil {
			if reasonErr := assertReason(reason); reasonErr != nil {
				msg = fmt.Sprintf("function panicked like expected, but reason assertion failed: %v", reasonErr)
				return
			}
		}

		result = true
		msg = "function panicked like expected"
	}()

	f()

	return tt, result, msg
}

// ZeroValue checks if a value is equal to the zero value of its type.
// Only comparable types are supported: for slices, maps or functions, compare to nil instead
// (like test.Assert(t, values == nil)), or use Compare.
// This is usually used like test.Assert(check.ZeroValue(t, 0)).
func ZeroValue[T comparable](t test.TestingT, v T) (test.TestingT, bool, string) {
	var zero T

	// %T on a value of an interface type gives its dynamic type (or <nil>), unlike on a pointer to it
	typeName := fmt.Sprintf("%T", &zero)[1:]

	if v != zero {
		return t, false, fmt.Sprintf("expected %#v (%s's zero value), got %v", zero, typeName, v)
	}

	return t, true, fmt.Sprintf("%#v is the zero value of type %s", v, typeName)
}
