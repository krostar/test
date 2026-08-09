package ok

import "errors"

type firework struct{}

func launch(f *firework) error {
	return errors.New("boom")
}

func Awesome() error {
	f := new(firework)
	return launch(f)
}

func run(fn func() error) error {
	return fn()
}

func Nested() error {
	f := new(firework)
	return run(func() error { return launch(f) })
}
