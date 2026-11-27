package frontend

import (
	"strconv"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// Read only the emitted unit between a parameter input and its first br.
func horsePar7FollowingUnit(t *testing.T, input *html.Node) string {
	t.Helper()
	var unit strings.Builder
	for n := input.NextSibling; n != nil; n = n.NextSibling {
		if n.Type == html.ElementNode && n.Data == "br" {
			return strings.TrimSpace(unit.String())
		}
		if n.Type != html.TextNode {
			t.Fatal("parameter unit no longer immediately precedes its original br")
		}
		unit.WriteString(n.Data)
	}
	t.Fatal("parameter unit lost its original br")
	return ""
}

func horsePar7Parameters(t *testing.T, output string) []*html.Node {
	t.Helper()
	var parameters []*html.Node
	for _, input := range horseTestFindAll(t, output, "input") {
		if strings.HasPrefix(nodeAttr(input, "name"), "par") {
			parameters = append(parameters, input)
		}
	}
	if len(parameters) != 13 {
		t.Fatal("par7 restoration changed the original thirteen parameters")
	}
	return parameters
}

func TestHorsePar7RestoredUnitMatchesOriginalBothBranches(t *testing.T) {
	for _, version := range []string{"1", "2", "3", "4", "original-next"} {
		v := horseTestView(HorseConfig, version)
		output := horseTestRender(t, v)
		parameters := horsePar7Parameters(t, output)
		unit := horsePar7FollowingUnit(t, parameters[7])
		want := "\u5206\u949f"
		count := 1
		if version == "1" {
			want, count = "", 0
		}
		if unit != want || strings.Count(output, "\u5206\u949f") != count {
			t.Fatalf("source version %q: par7 unit %q, want %q exactly at par7", version, unit, want)
		}
	}
}

func TestHorsePar7RestorationPreservesUnitsControlsValuesSubmitAndReturn(t *testing.T) {
	for _, version := range []string{"1", "2", "3", "4", "original-next"} {
		for _, lang := range []string{"0", "1", "2"} {
			v := horseTestView(HorseConfig, version)
			v.Lang = lang
			output := horseTestRender(t, v)
			parameters := horsePar7Parameters(t, output)
			for i, input := range parameters {
				size := "8"
				if i >= 10 {
					size = "5"
				}
				if nodeAttr(input, "type") != "text" || nodeAttr(input, "name") != "par"+strconv.Itoa(i) || nodeAttr(input, "size") != size || nodeAttr(input, "value") != v.Config.Parameters[i] || nodeAttr(input, "disabled") != "" {
					t.Fatalf("version %q lang %q: original parameter %d changed", version, lang, i)
				}
			}
			for i, unit := range map[int]string{0: "%", 11: "\u6b21(0\u4e0d\u9650\u5236)", 12: v.MoneyName + "(0\u4e0d\u9650\u5236)"} {
				if horsePar7FollowingUnit(t, parameters[i]) != unit {
					t.Fatalf("version %q: original par%d unit changed", version, i)
				}
			}
			for _, i := range []int{1, 2, 3, 4, 5, 6, 8, 9, 10} {
				if horsePar7FollowingUnit(t, parameters[i]) != "" {
					t.Fatalf("version %q: unrelated par%d gained unit", version, i)
				}
			}
			forms := horseTestFindAll(t, output, "form")
			if len(forms) != 1 || nodeAttr(forms[0], "name") != "f" || nodeAttr(forms[0], "method") != "post" || nodeAttr(forms[0], "action") != horsePath(HorseConfig) {
				t.Fatal("par7 restoration changed the original form")
			}
			wantHidden := []NativeHiddenField{{Name: "action", Value: "gomod"}}
			if version == "1" {
				wantHidden = append(wantHidden, NativeHiddenField{Name: "siteid", Value: v.SiteID}, NativeHiddenField{Name: "classid", Value: v.ClassID})
			} else {
				wantHidden = append(wantHidden, NativeHiddenField{Name: "classid", Value: v.ClassID}, NativeHiddenField{Name: "siteid", Value: v.SiteID})
			}
			wantHidden = append(wantHidden, NativeHiddenField{Name: "backtype", Value: v.Config.BackType})
			if version == "1" {
				wantHidden = append(wantHidden, NativeHiddenField{Name: "chkall", Value: *v.Config.CheckAll})
			}
			wantHidden = append(wantHidden, NativeHiddenField{Name: "sid", Value: v.SID})
			var hidden []*html.Node
			var submits []*html.Node
			for _, input := range horseTestFindAll(t, output, "input") {
				switch nodeAttr(input, "type") {
				case "hidden":
					hidden = append(hidden, input)
				case "submit":
					submits = append(submits, input)
				}
			}
			if len(hidden) != len(wantHidden) || len(submits) != 1 {
				t.Fatal("par7 restoration changed original submission controls")
			}
			for i, field := range wantHidden {
				if nodeAttr(hidden[i], "name") != field.Name || nodeAttr(hidden[i], "value") != field.Value {
					t.Fatal("par7 restoration changed original hidden order/value")
				}
			}
			name, save := "g", horseLang(lang, "\u4fdd \u5b58", "save")
			if version == "1" {
				name, save = "", horseLang(lang, "\u4fdd \u5b58", "Save")
			}
			if nodeAttr(submits[0], "name") != name || nodeAttr(submits[0], "value") != save {
				t.Fatal("par7 restoration changed original submit")
			}
			returns := 0
			for _, link := range horseTestFindAll(t, output, "a") {
				if nodeAttr(link, "href") == v.Config.Return.URL {
					returns++
				}
			}
			if returns != 1 || !strings.Contains(output, "source-vs") {
				t.Fatal("par7 restoration changed original return/GetVS")
			}
		}
	}
}
