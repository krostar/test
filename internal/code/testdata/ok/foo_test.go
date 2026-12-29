package ok

import "testing"

func Test_Awesome(t *testing.T) {
	if Awesome() == nil {
		t.Error("expected an error")
	}
}
