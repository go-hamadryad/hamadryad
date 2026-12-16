package cobra

import "testing"

// Kept in the first file of the package, so that when the nil branch of
// registerPlans is broken this test is what fails, by assertion, before any other
// test reaches RegisterPrebuilt(nil) and crashes the run.
func TestRegisterPrebuiltNilDoesNotPanic(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("RegisterPrebuilt(nil) panicked: %v", r)
		}
	}()
	RegisterPrebuilt(&Prebuilt{Format: PrebuiltFormat, Plans: []FlagPlan{{Set: "n", First: "x", Cap: 1}}})
	RegisterPrebuilt(nil)
	if RegisteredPrebuilt() != nil || planTable.Load() != nil {
		t.Fatal("RegisterPrebuilt(nil) left tables or plans in place")
	}
}
