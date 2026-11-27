package frontend

import (
	"strings"
	"testing"
)

func TestClanBranchSpacingMainOriginalVersionTail(t *testing.T) {
	for _, version := range []string{"1", "2", "3", "4"} {
		t.Run(version, func(t *testing.T) {
			v := clanTestView(ClanMain, version)
			v.Main.DefaultPower = "POWER-FINAL"
			got := clanTestBody(t, v)
			marker := "<br/>\u65b0\u6210\u5458\u9ed8\u8ba4\u6218\u6597\u529b:POWER-FINAL"
			if version == "1" {
				if !strings.Contains(got, marker+"<br/>") {
					t.Fatal("original compact power tail line break omitted")
				}
			} else if !strings.Contains(got, marker+"</div>") || strings.Contains(got, marker+"<br/>") {
				t.Fatal("original else power tail acquired an extra line break")
			}
		})
	}
}

func TestClanBranchSpacingPurchaseButtonBreakInsideModernFormOnly(t *testing.T) {
	for _, kind := range []ClanPageKind{ClanBuyMembers, ClanBuyPower, ClanBuyAdminPower} {
		for _, version := range []string{"1", "2", "3", "4"} {
			t.Run(string(kind)+"/"+version, func(t *testing.T) {
				got := clanTestBody(t, clanTestView(kind, version))
				if version == "1" {
					if !strings.Contains(got, "</button></form><br/><br/>") || strings.Contains(got, "</button><br/></form>") {
						t.Fatal("original compact two outside-form line breaks changed")
					}
				} else if !strings.Contains(got, `type="submit" name="g" value="`+"\u786e\u5b9a"+`"/><br/></form>`) {
					t.Fatal("modern purchase lost its original submit/form-internal line break")
				}
			})
		}
	}
}

func TestClanBranchSpacingNonpurchaseModernFormsUnchanged(t *testing.T) {
	for _, kind := range []ClanPageKind{ClanCreate, ClanJoin, ClanSetup, ClanConfig, ClanDissolve} {
		for _, version := range []string{"2", "3", "4"} {
			got := clanTestBody(t, clanTestView(kind, version))
			if !strings.Contains(got, `type="submit" name="g"`) || strings.Contains(got, `"/><br/></form>`) {
				t.Fatalf("purchase-only line break leaked into %s source version %s", kind, version)
			}
		}
	}
}
