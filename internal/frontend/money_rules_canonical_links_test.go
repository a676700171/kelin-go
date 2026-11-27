package frontend

import (
	"bytes"
	"strings"
	"testing"
)

func TestMoneyRulesCanonicalRelatedDestinations(t *testing.T) {
	view := rankRulesTestMoney()
	var body bytes.Buffer
	if err := RenderMoneyRules(&body, view); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/bbs/totimeinfo.html", "/bbs/tolvlinfo.html", "/bbs/toxunzhanginfo.html", "/bbs/togroupinfo.html"} {
		if !strings.Contains(body.String(), path+"?") {
			t.Fatalf("canonical related destination omitted: %s", path)
		}
	}
	for _, alias := range []string{"/bbs/toXunZhangInfo.html", "/bbs/toGroupInfo.html", ".aspx"} {
		if strings.Contains(body.String(), alias) {
			t.Fatalf("unregistered related alias emitted: %s", alias)
		}
	}
}

func TestMoneyRulesRejectsMixedCaseRelatedAliases(t *testing.T) {
	for _, item := range []struct {
		key, canonical, alias string
	}{
		{"medals", "/bbs/toxunzhanginfo.html", "/bbs/toXunZhangInfo.html"},
		{"group", "/bbs/togroupinfo.html", "/bbs/toGroupInfo.html"},
	} {
		t.Run(item.key, func(t *testing.T) {
			view := rankRulesTestMoney()
			for i := range view.Related {
				if view.Related[i].Key == item.key {
					view.Related[i].URL = strings.Replace(view.Related[i].URL, item.canonical, item.alias, 1)
				}
			}
			if err := ValidateMoneyRulesView(view); err == nil {
				t.Fatal("unregistered mixed-case related alias accepted")
			}
		})
	}
}
