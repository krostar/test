# krostar/test

[![Go Reference](https://pkg.go.dev/badge/github.com/krostar/test.svg)](https://pkg.go.dev/github.com/krostar/test)
![Go Version](https://img.shields.io/badge/Go-1.27+-00ADD8.svg)

A lightweight, dependency-minimal testing library for Go that provides detailed assertion messages through source code analysis.
Designed to make your tests as clear, readable, and maintainable as the code being tested.

## Why

- **Simplicity**: Write standard Go expressions in your tests without learning a complex API
- **Clarity**: Get error messages that directly relate to your test code through source analysis
- **Minimalism**: Enjoy a small, focused API instead of numerous specialized assertions
- **Readability**: Keep your test code looking like regular Go code
- **Composability**: Easily create custom test checks

## Installation

```bash
go get github.com/krostar/test
```

## Quick start

### Assert and Require

The library exposes two main functions:

- `Assert(t, condition, [msg...])`: Reports test failure if condition is false but continues execution
- `Require(t, condition, [msg...])`: Reports test failure and stops execution immediately if condition is false

```go
package foo

import (
    "context"
    "errors"
    "testing"

    "github.com/krostar/test"
)

func Test_Something(t *testing.T) {
    got := 42
    want := 24

    test.Assert(t, got == want)

    err := errors.New("test error")
    test.Assert(t, errors.Is(err, context.Canceled), "context should have canceled and produced an error")
}
```

Output:

```sh
go test -v ./...
=== RUN   Test_Something
test_test.go:15: Error: got is not equal to want
test_test.go:18: Error: context.Canceled is not in the error tree of err [context should have canceled and produced an error]
--- FAIL: Test_Something (0.36s)

FAIL
```

### Automatic error messages

The library generates detailed error messages by analyzing your test expressions:

```go
// With simple expressions
test.Assert(t, user.Name == "John")
// Error: user.Name is not equal to "John"

// With compound expressions
test.Assert(t, err == nil && user != nil)
// Error: err is not nil, or user is nil

// With function calls
test.Assert(t, strings.Contains(response, "success"))
// Error: response does not contain "success"
```

Additional context can be provided after the condition, either as plain values or as a format string followed by its arguments:

```go
test.Assert(t, user.Age >= 18, "user %s should be an adult", user.Name)
// Error: user.Age is less than 18 [user John should be an adult]
```

### How it works, and what it implies

Messages are built by parsing the source code of the test package, the first time a message is needed
(which by default means on the first failing assertion, passing assertions cost nothing).

- The sources of the tests must be available where the tests run, which is the case with `go test`.
  Test binaries built with `-trimpath`, or executed without their sources, cannot be analyzed.
  Neither can test files that are excluded by default through build tags (`//go:build integration`).
- Write one assertion per line: runtime information does not allow to tell apart
  multiple assertions written on the same line, so the first one would always be described.
- Call assertions directly: a deferred assertion (`defer test.Assert(...)`), or one called through
  another name (`assert := test.Assert`), cannot be located in the sources.
- Parsing the package takes some time (a fraction of a second, once per package), only for tests that fail.

When an expression cannot be analyzed, the assertion still behaves properly but its message is less detailed
(`Error: assertion failed`, along with the reason why the analysis failed and any custom message).

### Success messages

Assertions are silent when they pass. To also get a message for passing assertions (to review what a test really
checks, for example), either set `test.SuccessMessageEnabled` to `true`, or provide the `-check.display-success-messages`
flag to the test binary:

```sh
go test -v . -check.display-success-messages
=== RUN   Test_Something
test_test.go:13: Success: got is equal to want
```

### Built-in checks

The `check` package provides several built-in checks for common testing scenarios:

```go
import (
    "context"
    "testing"
    "time"

    "github.com/krostar/test"
    "github.com/krostar/test/check"
)

func TestChecks(t *testing.T) {
    // Deep comparison, using go-cmp (its options can be provided as additional parameters)
    got := map[string]int{"a": 1, "b": 2}
    want := map[string]int{"b": 2, "a": 1}
    test.Assert(check.Compare(t, got, want))

    // Wait for async condition: retried every 100ms, until it passes or the context expires
    ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
    defer cancel()

    test.Assert(check.Eventually(ctx, t, func(ctx context.Context) error {
        // Check some condition that may take time to become true
        return nil
    }, time.Millisecond*100))

    // Verify a function panics
    test.Assert(check.Panics(t, func() { panic("boom") }, nil))

    // Invert a check
    test.Assert(check.Not(check.Panics(t, func() { panic("boom") }, nil)))

    // Verify zero values
    test.Assert(check.ZeroValue(t, 0))
}
```

### Custom Checks

A check is any function returning a testing type, a result, and a message describing that result.
You can easily create custom checks to extend functionality:

```go
func IsValidUser(t test.TestingT, user *User) (test.TestingT, bool, string) {
    if user == nil {
        return t, false, "user is nil"
    }

    if user.ID == 0 {
        return t, false, "user ID should not be zero"
    }

    if user.Name == "" {
        return t, false, "user name should not be empty"
    }

    return t, true, "user is valid"
}

// Usage
test.Assert(IsValidUser(t, user))
```

## Test Doubles

The `double` package provides test doubles for testing code that uses a `testing.T` interface:

```go
import (
    "testing"

    "github.com/krostar/test"
    "github.com/krostar/test/double"
)

func TestWithSpy(t *testing.T) {
    // Create a spy on a fake to record calls
    spyT := double.NewSpy(double.NewFake())

    // Use the spy in your test
    functionUnderTest(spyT)

    // Verify calls were made
    spyT.ExpectRecords(t, false,
        double.SpyTestingTRecord{Method: "Logf", Inputs: []any{"Success: %s", double.SpyTestingTRecordIgnoreParam}},
    )

    // Verify test passed/failed
    spyT.ExpectTestToPass(t)
}
```

`double.NewFake()` is a testing type that does nothing (failing it has no effect, and does not stop the goroutine),
while `double.NewSpy(...)` records everything that happens to the testing type it wraps.
`Logf` is recorded with two inputs: its format, and all its arguments grouped in a `[]any`;
which is why a single `double.SpyTestingTRecordIgnoreParam` ignores all the arguments in the example above.

## Logging

The `logging` package redirects what the code under test logs to the log of the test,
where it is only displayed for failing tests (or with `-v`), next to the test that produced it:

```go
import (
    "log"
    "log/slog"
    "testing"

    "github.com/krostar/test/logging"
)

func TestWithLogs(t *testing.T) {
    // log/slog: every level is forwarded by default
    logger := slog.New(logging.NewSlogHandler(t))
    logger.Info("user created", "id", 42)
    // level=INFO id=42 user created

    // only forward warnings and above
    logger = slog.New(logging.NewSlogHandler(t, logging.SlogWithLevel(slog.LevelWarn)))

    // anything that writes to an io.Writer
    stdLogger := log.New(logging.NewWriter(t), "", 0)
    stdLogger.Println("hello")
}
```

## Development

The development environment (go, linters, formatters, ...) is provided through [nix](https://nixos.org):
`nix develop` (or [direnv](https://direnv.net)) sets up the shell, in which `just` lists the available recipes,
and `just ci` runs everything the continuous integration runs.

Without nix, a recent version of go is enough to run the tests:

```sh
go test -race ./...
```

`internal/compare` is a separate go module that compares this library with others (API, messages, benchmarks):
it has its own dependencies, so that they are not imposed on the users of the library.

## Comparison with Other Testing Libraries

| Library                 | API Design                                     | Implementation                                                                                          | Error Messages                                                                          | Maintenance                                                 |
| ----------------------- | ---------------------------------------------- | ------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------- | ----------------------------------------------------------- |
| **Go Standard Library** | ✅ Core functionality only                     | ✅ Standard go, no external dependencies                                                                | ❌ Basic messages requiring manual formatting                                           | ✅ Part of go core                                          |
| **stretchr/testify**    | ⚠️ Very large API with many similar assertions | ❌ Heavy use of reflection<br/>⚠️ Encourages using non native (suite), or often misused (mock) packages | ✅ Detailed error messages<br/>✅ Good diffs for complex types                          | ✅ Actively maintained<br/>✅ Well-established in community |
| **gotest.tools/v3**     | ✅ Minimalist and clear                        | ✅ Thin layer over go testing lib                                                                       | ✅ Detailed error messages<br/>✅ Good diffs for complex types                          | ✅ Actively maintained                                      |
| **matryer/is**          | ⚠️ Extremely minimalist API                    | ✅ Thin layer over go testing lib                                                                       | ⚠️ Basic but clear error messages                                                       | ❌ No longer actively maintained                            |
| **krostar/test**        | ✅ Minimalist and clear                        | ✅ Thin layer over go testing lib                                                                       | ✅ Detailed error messages<br/>⚠️ Diffs via go-cmp integration when using Compare check | ✅ Actively maintained                                      |
