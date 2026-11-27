package auth

import "testing"

func TestMissingRuntimeCultureLeavesStagesPending(t *testing.T) {
	p := NewWAPCultureSteps(nil)
	if p.IndexOf != nil || p.StartsWith != nil || p.IndexOfFrom != nil || p.EndsWith != nil {
		t.Fatal("missing runtime resource replaced by a culture fallback")
	}
}
