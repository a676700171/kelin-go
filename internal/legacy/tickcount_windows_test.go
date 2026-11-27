//go:build windows

package legacy

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

func TestWindowsTickCountMatchesActualCLRBracket(t *testing.T) {
	oracle := os.Getenv("KELIN_TEST_TICKCOUNT_ORACLE")
	if oracle == "" {
		t.Skip("requires the explicitly compiled private CLR observation tool")
	}
	for range 8 {
		before, err := EnvironmentTickCount()
		if err != nil {
			t.Fatal(err)
		}
		// Tool execution is confined to an opt-in test, never to business code.
		raw, err := exec.Command(oracle, "--tick").Output()
		if err != nil {
			t.Fatal(err)
		}
		after, err := EnvironmentTickCount()
		if err != nil {
			t.Fatal(err)
		}
		clr, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 32)
		elapsed := uint32(after) - uint32(before)
		if err != nil || elapsed > 30000 || uint32(int32(clr))-uint32(before) > elapsed {
			t.Fatal("actual CLR TickCount not inside Go native clock bracket", err, elapsed)
		}
	}
	t.Log("8 actual CLR TickCount readings inside Go native GetTickCount brackets; no wall timestamp, startup epoch or random source")
}
