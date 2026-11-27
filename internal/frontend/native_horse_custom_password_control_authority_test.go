package frontend

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// These are synthetic ownership/boundary fixtures, not genuine ToWML evidence.
func horseControlAuthorityValidBaseline(t *testing.T, ctx context.Context, v HorseTerminalView) {
	t.Helper()
	s := horsePasswordShellTestProvider(ctx, v)
	var out bytes.Buffer
	if err := RenderHorseTerminalWithShell(&out, ctx, v, s); err != nil {
		t.Fatalf("legal complete baseline failed: %v", err)
	}
	if out.Len() == 0 || s.claimCalls != 1 || s.calls != 0 || s.wholeCalls != 0 {
		t.Fatal("legal baseline did not write complete shell with one custom claim only")
	}
}

func TestHorseCustomPasswordFormEventAuthorityRejectsSingleAttribute(t *testing.T) {
	ctx := context.WithValue(context.Background(), struct{}{}, "synthetic-event-lease")
	v := horsePasswordShellTestView("3")
	horseControlAuthorityValidBaseline(t, ctx, v)
	s := horsePasswordShellTestProvider(ctx, v)
	old := "<form name=\"go\""
	if strings.Count(s.document.Template, old) != 1 {
		t.Fatal("event fixture must mutate exactly one original form")
	}
	// Keep the static action and every control unchanged; add only onsubmit.
	s.document.Template = strings.Replace(s.document.Template, old, old+" onsubmit=\"this.action='/games/horse/index.html';\"", 1)
	var out bytes.Buffer
	err := RenderHorseTerminalWithShell(&out, ctx, v, s)
	if err == nil || err.Error() != "horse password shell added control event authority" {
		t.Fatalf("wrong control-event rejection: %v", err)
	}
	if out.Len() != 0 || s.claimCalls != 1 || s.calls != 0 || s.wholeCalls != 0 {
		t.Fatal("event mutation wrote data or changed one-claim/no-resolve boundary")
	}
}

func TestHorseCustomPasswordReadonlyRejectsSingleAttribute(t *testing.T) {
	ctx := context.WithValue(context.Background(), struct{}{}, "synthetic-readonly-lease")
	v := horsePasswordShellTestView("4")
	horseControlAuthorityValidBaseline(t, ctx, v)
	s := horsePasswordShellTestProvider(ctx, v)
	old := "<input type=\"password\" name=\"needpassword\" class=\"txt\" value=\"\"/>"
	if strings.Count(s.document.Template, old) != 1 {
		t.Fatal("readonly fixture must mutate exactly one original empty password")
	}
	// The value stays empty and every other attribute stays byte-identical.
	s.document.Template = strings.Replace(s.document.Template, old, strings.TrimSuffix(old, "/>")+" readonly/>", 1)
	var out bytes.Buffer
	err := RenderHorseTerminalWithShell(&out, ctx, v, s)
	if err == nil || err.Error() != "horse password shell made original password readonly" {
		t.Fatalf("wrong original-password-readonly rejection: %v", err)
	}
	if out.Len() != 0 || s.claimCalls != 1 || s.calls != 0 || s.wholeCalls != 0 {
		t.Fatal("readonly mutation wrote data or changed one-claim/no-resolve boundary")
	}
}
