package double

import "reflect"

// spyTestingTRecordIgnoreParam is a special type used as a marker for parameters
// that should be ignored during comparison in Spy expectations.
type spyTestingTRecordIgnoreParam uint

// SpyTestingTRecordIgnoreParam is a sentinel value used in expected records
// to indicate that a particular parameter should be ignored during comparison.
// This is useful for testing calls with parameters that are unpredictable or irrelevant.
//
// Example:
//
//	spy.ExpectRecords(t, true, SpyTestingTRecord{
//		Method: "Logf",
//		Inputs: []any{"Error: %v", SpyTestingTRecordIgnoreParam}, // Don't care about the exact error
//	})
//
// As Logf records all its arguments as a single input (see Spy.Logf), the marker above
// ignores all of them at once.
const SpyTestingTRecordIgnoreParam = spyTestingTRecordIgnoreParam(42)

// SpyTestingTRecord represents a single method call recorded by Spy.
// It captures the method name along with its inputs and outputs.
type SpyTestingTRecord struct {
	Method  string // Name of the method called, like "Logf"
	Inputs  []any  // Arguments passed to the method (if any), see each Spy method for details
	Outputs []any  // Return values from the method (if any)
}

// seemsEqualTo compares two SpyTestingTRecord instances for practical equality.
// It implements a special comparison that:
//   - Requires method names to match exactly
//   - Handles function values specially (only comparing nil status)
//   - Ignores parameters marked with SpyTestingTRecordIgnoreParam
//   - Requires the same number of parameters in the same positions
//
// This method is used by ExpectRecords to determine if an expected record
// matches an actual record.
func (a SpyTestingTRecord) seemsEqualTo(b SpyTestingTRecord) bool {
	if a.Method != b.Method {
		return false
	}

	isIgnored := func(param any) bool {
		_, ignored := param.(spyTestingTRecordIgnoreParam)
		return ignored
	}

	paramsSeemEqual := func(x, y []any) bool {
		if len(x) != len(y) {
			return false
		}

		for i := range x {
			// either side explicitly marked as ignored: skip this parameter
			if isIgnored(x[i]) || isIgnored(y[i]) {
				continue
			}

			// functions are not comparable: the best that can be done is to check
			// that both are functions of the same type, and are both nil or both set
			if vx, vy := reflect.ValueOf(x[i]), reflect.ValueOf(y[i]); vx.IsValid() && vy.IsValid() && vx.Kind() == reflect.Func {
				if vx.Type() != vy.Type() || vx.IsNil() != vy.IsNil() {
					return false
				}

				continue
			}

			if !reflect.DeepEqual(x[i], y[i]) {
				return false
			}
		}

		return true
	}

	return paramsSeemEqual(a.Inputs, b.Inputs) && paramsSeemEqual(a.Outputs, b.Outputs)
}
