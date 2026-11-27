package render

import (
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestOriginalAccountLatestMyFileKeepsOriginalBody(t *testing.T) {
	for _, ver := range []string{"1", "2", "5"} {
		for _, web := range []string{"", "<WEB>[view]</WEB>", "custom without marker"} {
			v := standardPersonalRenderCase(ver, "before[myfile]after", web)
			old, current := newPersonalRenderFixture(t, v), newPersonalRenderFixture(t, v)
			current.mp.LatestLayoutOnly = true
			oldEnd, oldErr := old.render("myfile")
			end, err := current.render("myfile")
			if err != nil || oldErr != nil || end != oldEnd || !slices.Equal(old.myfile.StrHTML, current.myfile.StrHTML) {
				t.Fatal("original dynamic body or End changed", ver, web, err, oldErr)
			}
			if ver == "1" || end {
				if !slices.Equal(old.f.output, current.f.output) || !reflect.DeepEqual(old.f.events, current.f.events) {
					t.Fatal("WML or custom WEB changed")
				}
				continue
			}
			out := current.f.output.String()
			for _, forbidden := range []string{"wapstyle/skin.aspx", "wapstyle/mobileua.aspx", "kl-modern-", "/modern/"} {
				if strings.Contains(out, forbidden) {
					t.Fatal("retired chooser or newer shell returned", forbidden)
				}
			}
			for _, match := range regexp.MustCompile(`href="([^"]+)"`).FindAllStringSubmatch(old.f.output.String(), -1) {
				if strings.Contains(match[1], "wapstyle/skin.aspx") || strings.Contains(match[1], "wapstyle/mobileua.aspx") {
					continue
				}
				if !strings.Contains(out, match[0]) {
					t.Fatal("original action/SID lost", match[1])
				}
			}
			if !strings.Contains(out, `class="mylink"`) || !strings.Contains(out, "DOWN") {
				t.Fatal("original footer removed")
			}
		}
	}
}

func TestOriginalAccountLatestSettingsKeepsOriginalContract(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_modify_user_info_render.json")
	if err != nil {
		t.Fatal(err)
	}
	var data struct{ Cases []profileRenderCase }
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	for _, v := range data.Cases {
		t.Run(v.Name, func(t *testing.T) {
			f := newProfileRenderFixture(t, v)
			f.dirSteps.LatestLayoutOnly = true
			wml := personalRenderEqual(v.Input["ver"], "1")
			if !wml {
				f.dirSteps.UA = func(legacy.Text, legacy.Text, legacy.Text, legacy.Text, int) (legacy.Text, error) {
					t.Fatal("latest-only must not render retired UA chooser")
					return nil, nil
				}
			}
			end, err := f.run("userinfo")
			if err != nil || end != v.Ended {
				t.Fatal("original End changed", end, err)
			}
			if wml {
				if !slices.Equal(f.f.output, v.Output) || !reflect.DeepEqual(f.f.events, v.Events) {
					t.Fatal("original WML changed")
				}
				return
			}
			out := f.f.output.String()
			if !slices.Equal(f.f.output, originalSettingsWithoutRetiredChooser(v.Output, v.Input)) {
				t.Fatal("full original UTF-16 output changed beyond retired chooser")
			}
			if strings.Contains(out, "mobileua.aspx") || strings.Contains(out, "/modern/") || strings.Contains(out, "kl-modern-") {
				t.Fatal("retired/new-package UI returned")
			}
			// Preserve exact original non-retired action attributes, including
			// case, site/SID/backurl and repeated WEB [view] occurrences.
			for _, m := range regexp.MustCompile(`href="[^"]+"`).FindAllString(v.Output.String(), -1) {
				if strings.Contains(m, "mobileua.aspx") {
					continue
				}
				if strings.Count(out, m) != strings.Count(v.Output.String(), m) {
					t.Fatal("original link/count changed", m)
				}
			}
			withoutDisplayWrites := func(events []bookLockRenderEvent) []bookLockRenderEvent {
				var filtered []bookLockRenderEvent
				for _, e := range events {
					if e.Stage == "write" || e.Stage == "ua" || e.Stage == "convert" && len(e.Values) > 0 && strings.HasPrefix(e.Values[0].String(), "UA[") {
						continue
					}
					filtered = append(filtered, e)
				}
				return filtered
			}
			if !reflect.DeepEqual(withoutDisplayWrites(f.f.events), withoutDisplayWrites(v.Events)) {
				t.Fatal("WEB/clear/convert/End/Down order changed")
			}
		})
	}
}

func originalSettingsWithoutRetiredChooser(output legacy.Text, input map[string]legacy.Text) legacy.Text {
	t := legacy.TextFromString
	retired := bookReplyRenderConcat(t(`<a href="`), input["http_start"], t("wapstyle/mobileua.aspx?siteid="), input["siteid"],
		t("&amp;sid="), input["sid"], t("&amp;backurl="), t(legacy.URLEncode(bookReplyRenderConcat(t("bbs/modifyuserinfo.aspx?siteid="), input["siteid"]))),
		t("\">08.\u4fee\u6539\u624b\u673a\u578b\u53f7</a><br />C[UA["), input["myua"], t("]]"))
	result := legacy.Text{}
	for i := 0; i < len(output); {
		if len(output)-i >= len(retired) && slices.Equal(output[i:i+len(retired)], retired) {
			i += len(retired)
		} else {
			result = append(result, output[i])
			i++
		}
	}
	return result
}

// The original saved directory cases use ver1/ver2. This exercises the ver5
// transport value against the unchanged original HTML branch, not a new oracle.
func TestOriginalAccountLatestSettingsVersion5(t *testing.T) {
	txt := legacy.TextFromString
	for _, web := range []string{"", "[view]middle[view]", "manual without marker"} {
		v := profileRenderCase{Input: map[string]legacy.Text{
			"ver": txt("5"), "http_start": txt("/root/"), "siteid": txt("1000"), "userid": txt("1001"),
			"classid": txt("0"), "sid": append(txt("sid<&"), 0xd800), "lang": txt("0"), "myua": txt("OldPhone"),
		}, Web: txt(web)}
		old, current := newProfileRenderFixture(t, v), newProfileRenderFixture(t, v)
		current.dirSteps.LatestLayoutOnly = true
		oldEnd, oldErr := old.run("userinfo")
		end, err := current.run("userinfo")
		if err != nil || oldErr != nil || end != oldEnd || !slices.Equal(current.f.output, originalSettingsWithoutRetiredChooser(old.f.output, v.Input)) {
			t.Fatal("ver5 original HTML branch changed beyond retired chooser", web, err, oldErr)
		}
	}
}
