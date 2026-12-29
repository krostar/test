// Package double provides test doubles of the testing type used by assertions.
//
// They are meant to test code that itself takes a testing type (custom checks, test
// helpers, ...), without failing the test that exercises it:
//   - Fake is a TestingT that does nothing;
//   - Spy wraps a TestingT to record what happens to it, and provides expectations
//     about recorded calls, logs, and whether the test failed.
package double
