package double

import (
	"context"
	"testing"
)

func Test_Fake(t *testing.T) {
	t.Run("zero value is usable", func(t *testing.T) {
		var fake Fake

		fake.Helper()
		fake.Cleanup(func() { t.Error("cleanup function should have been dropped") })
		fake.Fail()
		fake.FailNow()
		fake.Log("hello")
		fake.Logf("hello %s", "world")

		if fake.Context() != context.Background() {
			t.Error("expected the background context")
		}
	})

	t.Run("default", func(t *testing.T) {
		fake := NewFake()

		fake.Cleanup(func() { t.Error("cleanup function should have been dropped") })

		if fake.Context() != context.Background() {
			t.Error("expected the background context")
		}
	})

	t.Run("with options", func(t *testing.T) {
		var cleanups []func()

		fake := NewFake(
			FakeWithContext(t.Context()),
			FakeWithRegisterCleanup(func(f func()) { cleanups = append(cleanups, f) }),
		)

		called := false
		fake.Cleanup(func() { called = true })

		if len(cleanups) != 1 {
			t.Fatalf("expected one registered cleanup function, got %d", len(cleanups))
		}

		cleanups[0]()

		if !called {
			t.Error("expected the registered function to be the provided one")
		}

		if fake.Context() != t.Context() {
			t.Error("expected the provided context")
		}
	})
}
