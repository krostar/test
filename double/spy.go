package double

import (
	"context"
	"fmt"
	"sync"

	"github.com/krostar/test/internal"
)

// TestingT is an interface for testing types, mirroring the standard library's *testing.T.
type TestingT = internal.TestingT

// Spy implements the TestingT interface and records all method calls for later verification.
// It's useful for testing assertions and other test utilities by wrapping another TestingT
// implementation and intercepting all method calls.
//
// A Spy is safe for concurrent use.
type Spy struct {
	m           sync.RWMutex // mutex to protect concurrent access
	underlyingT TestingT     // the wrapped TestingT implementation

	failed  bool                // tracks whether Fail or FailNow was called
	logs    []string            // stores all messages logged with Log and Logf, once formatted
	records []SpyTestingTRecord // stores all method calls with their inputs and outputs
}

// NewSpy creates a new Spy that wraps the provided TestingT implementation.
// All method calls on the returned Spy will be recorded and also delegated
// to the underlying TestingT instance.
//
// This allows test code to verify the behavior of code that uses a TestingT
// without failing the actual test unless explicitly checked.
//
// Wrapping a Fake is the usual choice. A real *testing.T can be wrapped too, but then
// failures are forwarded to it, and logs are attributed to this package instead of the
// test file, as Helper cannot be forwarded on behalf of the caller.
func NewSpy(underlyingT TestingT) *Spy {
	return &Spy{underlyingT: underlyingT}
}

// Helper implements the TestingT interface.
func (spy *Spy) Helper() {
	spy.record(SpyTestingTRecord{Method: "Helper"}, nil)
	spy.underlyingT.Helper()
}

// Cleanup implements the TestingT interface.
// The function is recorded as the only input of the call.
func (spy *Spy) Cleanup(cleanupFunc func()) {
	spy.record(SpyTestingTRecord{Method: "Cleanup", Inputs: []any{cleanupFunc}}, nil)
	spy.underlyingT.Cleanup(cleanupFunc)
}

// Fail implements the TestingT interface.
func (spy *Spy) Fail() {
	spy.record(SpyTestingTRecord{Method: "Fail"}, func() { spy.failed = true })
	spy.underlyingT.Fail()
}

// FailNow implements the TestingT interface.
//
// Warning: whether the calling goroutine is stopped depends on the underlying TestingT.
// A Fake does not stop it, so the code under test keeps running after a failed requirement.
func (spy *Spy) FailNow() {
	spy.record(SpyTestingTRecord{Method: "FailNow"}, func() { spy.failed = true })
	spy.underlyingT.FailNow()
}

// Log implements the TestingT interface.
// Each argument is recorded as an input of the call.
func (spy *Spy) Log(args ...any) {
	spy.record(SpyTestingTRecord{Method: "Log", Inputs: args}, func() {
		spy.logs = append(spy.logs, fmt.Sprint(args...))
	})
	spy.underlyingT.Log(args...)
}

// Logf implements the TestingT interface.
// The call is recorded with exactly two inputs: the format, and the arguments grouped in
// a single []any (nil when there is none). For example Logf("%s is %d", "answer", 42) is recorded as:
//
//	SpyTestingTRecord{Method: "Logf", Inputs: []any{"%s is %d", []any{"answer", 42}}}
func (spy *Spy) Logf(format string, args ...any) {
	spy.record(SpyTestingTRecord{Method: "Logf", Inputs: []any{format, args}}, func() {
		spy.logs = append(spy.logs, fmt.Sprintf(format, args...))
	})
	spy.underlyingT.Logf(format, args...)
}

// Context implements the TestingT interface.
// The returned context is recorded as the only output of the call.
func (spy *Spy) Context() context.Context {
	ctx := spy.underlyingT.Context()
	spy.record(SpyTestingTRecord{Method: "Context", Outputs: []any{ctx}}, nil)

	return ctx
}

// record stores a method call.
// Calls are recorded before being delegated, and the lock is not held while delegating:
// the underlying TestingT is free to never return (like a real FailNow does), or to call the spy back.
func (spy *Spy) record(record SpyTestingTRecord, update func()) {
	spy.m.Lock()
	defer spy.m.Unlock()

	spy.records = append(spy.records, record)

	if update != nil {
		update()
	}
}
