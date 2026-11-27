package legacy

import (
	_ "embed"
	"encoding/json"
	"testing"
)

//go:embed testdata/csharp_visit_agent.json
var visitAgentOracle []byte

func TestVisitAgentAgainstOriginalDLL(t *testing.T) {
	var cases []struct{ Input, Browser, System string }
	if err := json.Unmarshal(visitAgentOracle, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) != 8 {
		t.Fatal("incomplete UA evidence")
	}
	for _, c := range cases {
		browser, system := VisitAgent(c.Input)
		if browser != c.Browser || system != c.System {
			t.Fatal("visit UA mapping differs from original DLL")
		}
	}
}
