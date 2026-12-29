package double

import (
	"context"
)

// Fake implements a minimal TestingT that does nothing.
// It's useful for tests that need a TestingT but don't need its real behavior.
//
// In particular failing a Fake has no effect (FailNow does not stop the calling goroutine),
// nothing is logged, and by default cleanup functions are dropped without being called.
// Wrap it in a Spy to observe what happened to it.
//
// The zero value is usable and behaves like the value returned by NewFake without options.
type Fake struct {
	o *fakeOptions
}

// NewFake creates a new Fake test double.
func NewFake(opts ...FakeOption) *Fake {
	o := &fakeOptions{
		registerCleanup: func(func()) {},
		context:         context.Background(),
	}

	for _, opt := range opts {
		opt(o)
	}

	return &Fake{o: o}
}

// Helper implements the TestingT interface.
// This is a no-op implementation.
func (Fake) Helper() {}

// Cleanup implements the TestingT interface.
// The function is handed to the registration function set with FakeWithRegisterCleanup.
// By default there is none: the function is dropped, and never called.
func (t Fake) Cleanup(f func()) {
	if t.o != nil {
		t.o.registerCleanup(f)
	}
}

// Fail implements the TestingT interface.
// This is a no-op implementation.
func (Fake) Fail() {}

// FailNow implements the TestingT interface.
// This is a no-op implementation: unlike with a real test, the calling goroutine is not stopped.
func (Fake) FailNow() {}

// Log implements the TestingT interface.
// This is a no-op implementation.
func (Fake) Log(...any) {}

// Logf implements the TestingT interface.
// This is a no-op implementation.
func (Fake) Logf(string, ...any) {}

// Context implements the TestingT interface.
// Returns the context specified during creation, or background context by default.
func (t Fake) Context() context.Context {
	if t.o == nil {
		return context.Background()
	}

	return t.o.context
}
