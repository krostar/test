package double

import (
	"slices"
	"strings"

	gocmp "github.com/google/go-cmp/cmp"
	gocmpopts "github.com/google/go-cmp/cmp/cmpopts"
)

// ExpectRecords verifies that the spy contains the expected method call records.
//
// Two matching modes are supported:
//   - Strict mode (strict=true): the actual records must exactly match the expected records,
//     in the same order.
//   - Non-strict mode (strict=false): every expected record must be found in the actual
//     records, but the order doesn't matter and extra actual records are ignored.
//
// In both modes an actual record matches at most one expected record: expecting the same
// record twice requires the call to be made twice. In non-strict mode, an actual record is
// matched with the first expected record it fits: list the records ignoring some values
// (SpyTestingTRecordIgnoreParam) after the ones that do not.
//
// Records are compared by method name, inputs and outputs. Functions cannot be compared, so
// they only match on being nil or not. Use SpyTestingTRecordIgnoreParam to ignore a value.
//
// The method fails the test if the verification doesn't pass.
func (spy *Spy) ExpectRecords(t TestingT, strict bool, expected ...SpyTestingTRecord) {
	spy.m.RLock()
	defer spy.m.RUnlock()

	gocmpOpts := []gocmp.Option{gocmp.Comparer(func(a, b SpyTestingTRecord) bool { return a.seemsEqualTo(b) })}

	t.Helper()

	if strict {
		if diff := gocmp.Diff(spy.records, expected, append(gocmpOpts, gocmpopts.EquateEmpty())...); diff != "" {
			t.Logf("Expected provided records to match (-actual +expected)\n%s", diff)
			t.Fail()
		}
		return
	}

	foundExpected := make([]bool, len(expected))

	for _, actual := range spy.records {
		for i, exp := range expected {
			if !foundExpected[i] && actual.seemsEqualTo(exp) {
				foundExpected[i] = true
				break
			}
		}
	}

	var missingExpectedRecords []SpyTestingTRecord
	for i, exp := range expected {
		if !foundExpected[i] {
			missingExpectedRecords = append(missingExpectedRecords, exp)
		}
	}

	if len(missingExpectedRecords) > 0 {
		t.Logf("Missing expected records:\n%s", gocmp.Diff([]SpyTestingTRecord{}, missingExpectedRecords, gocmpOpts...))
		t.Fail()
	}
}

// ExpectNoLogs verifies that no logs were captured by the spy.
// Fails the test if any logs were captured.
// This is useful for ensuring that no messages were logged during the test.
func (spy *Spy) ExpectNoLogs(t TestingT) {
	spy.m.RLock()
	defer spy.m.RUnlock()

	t.Helper()

	if len(spy.logs) > 0 {
		t.Logf("Expected no logs, got:\n\t%s", strings.Join(spy.logs, "\n"))
		t.Fail()
	}
}

// ExpectLogsToContain verifies that all the provided strings are contained within the spy's logs.
// Fails the test if any of the strings are not found in the logs, joined with new lines.
// This is useful for verifying that specific messages were logged during the test.
func (spy *Spy) ExpectLogsToContain(t TestingT, expect string, more ...string) {
	spy.m.RLock()
	defer spy.m.RUnlock()

	t.Helper()

	log := strings.Join(spy.logs, "\n")

	for _, str := range slices.Concat([]string{expect}, more) {
		if !strings.Contains(log, str) {
			t.Logf("Expected log to contain message:\nexpected: %s\nlog: %s", str, log)
			t.Fail()
		}
	}
}

// ExpectTestToFail verifies that the test failed.
// Fails the test if no failure was recorded.
// This is useful for testing assertion functions that should fail tests.
func (spy *Spy) ExpectTestToFail(t TestingT) {
	spy.m.RLock()
	defer spy.m.RUnlock()

	t.Helper()

	if !spy.failed {
		t.Log("Expected test to fail but test succeeded")
		t.Fail()
	}
}

// ExpectTestToPass verifies that the test passed.
// Fails the test if any failure was recorded.
// This is useful for testing assertion functions that should pass tests.
func (spy *Spy) ExpectTestToPass(t TestingT) {
	spy.m.RLock()
	defer spy.m.RUnlock()

	t.Helper()

	if spy.failed {
		t.Log("Expected test to succeed but test failed")
		t.Fail()
	}
}
