package httpapp

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func TestNativeMemberRulesLevelWholeBodyToWMLRunsOnceAndKeepsCrossColumnMarkup(t *testing.T) {
	s, page, values, store := nativeRulesTestFrame(t, "2", "")
	store.site.LvlNumer = legacy.TextFromString("0_<b>left_right</b>")
	page.envelope.Site.LvlNumer = store.site.LvlNumer.String()
	starts, mids, extend, ubb := 0, []string{}, 0, 0
	var input string
	s.Formatting.ToWML.StartIntercept = func(value legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		starts++
		input = value.String()
		return value, nil
	}
	s.Formatting.ToWML.GetAllMid = func(value auth.WAPMidInput) (legacy.Text, error) {
		mids = append(mids, value.Module.String())
		return value.Source, nil
	}
	s.Formatting.ToWML.Extend = func(value legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { extend++; return value, nil }
	s.Formatting.ToWML.UBB = func(value legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { ubb++; return value, nil }
	view, err := s.levelView(context.Background(), nil, page, values)
	if err != nil || !view.FormattingConfirmed || view.FormattedBody == nil || starts != 1 || len(mids) != 31 || mids[0] != "getwml" || mids[30] != "wabao" || extend != 1 || ubb != 1 ||
		len(view.Rules.Rows) != 1 || view.Rules.Rows[0].Title != nil || view.Rules.Rows[0].Level != nil {
		t.Fatal(view, starts, mids, extend, ubb, err)
	}
	if !strings.HasPrefix(input, `<div class="subtitle">`) || !strings.Contains(input, "1:<b>left:right</b><br/>") ||
		!strings.Contains(input, "\u63a8\u8350\u5956\u52b1:6\u4e2a") || !strings.Contains(input, `data-link-key="return"`) || strings.Contains(input, ".aspx") {
		t.Fatal("converter did not receive the whole original native body", input)
	}
	var body bytes.Buffer
	if err := frontend.RenderMemberLevelRules(&body, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), "1:<b>left:right</b>") || strings.Contains(body.String(), "<b>left</b>:right") {
		t.Fatal("cross-column raw markup was converted or normalized per cell")
	}
}

func TestNativeMemberRulesLevelWholeBodyHandlesModuleAndLanguageTogether(t *testing.T) {
	s, page, values, store := nativeRulesTestFrame(t, "2", "")
	store.site.LvlNumer = legacy.TextFromString("0|10_[getwml=9]|{{.Values.literal}}_1|2")
	page.envelope.Site.LvlNumer = store.site.LvlNumer.String()
	page.display.Lang, page.context.Lang = legacy.TextFromString("1"), "1"
	build := s.Formatting.WML
	s.Formatting.WML = func(ctx context.Context, frame NativeMemberRulesFrame) (*auth.WAPWMLContext, error) {
		w, err := build(ctx, frame)
		if err == nil {
			w.DefaultLang = legacy.TextFromString("0")
		}
		return w, err
	}
	starts, traditional := 0, 0
	s.Formatting.ToWML.StartIntercept = func(value legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { starts++; return value, nil }
	s.Formatting.ToWML.GetAllMid = func(value auth.WAPMidInput) (legacy.Text, error) {
		if value.Module.String() == "getwml" {
			return value.Source.Replace("[getwml=9]", "<b>module</b>"), nil
		}
		return value.Source, nil
	}
	s.Formatting.ToWML.Traditional = func(value legacy.Text) (legacy.Text, error) {
		traditional++
		return value.Replace("\u7ecf\u9a8c", "\u7d93\u9a57"), nil
	}
	view, err := s.levelView(context.Background(), nil, page, values)
	if err != nil || starts != 1 || traditional != 1 || view.FormattedBody == nil {
		t.Fatal(view, starts, traditional, err)
	}
	var body bytes.Buffer
	if err := frontend.RenderMemberLevelRules(&body, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), "<b>module</b>") || !strings.Contains(body.String(), "\u7d93\u9a57\u83b7\u53d6:") || !strings.Contains(body.String(), "{{.Values.literal}}") || strings.Contains(body.String(), "[getwml=9]") {
		t.Fatal("body modules, language or literal braces lost")
	}
}

func TestNativeMemberRulesLevelZeroRowFailuresStillConvertTheCompleteBody(t *testing.T) {
	for _, tc := range []struct {
		name, config string
		failure      frontend.MemberRulesFailure
		exception    bool
	}{
		{"count", "0|1_title_1|2", frontend.MemberRulesCountMismatch, false},
		{"conversion", "bad_title_1", frontend.MemberRulesConfigurationError, true},
		{"columns", "0", frontend.MemberRulesConfigurationError, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, page, values, store := nativeRulesTestFrame(t, "2", "")
			store.site.LvlNumer = legacy.TextFromString(tc.config)
			page.envelope.Site.LvlNumer = store.site.LvlNumer.String()
			starts, exceptions := 0, 0
			s.Formatting.ExceptionText = func(err error) (legacy.Text, error) {
				exceptions++
				var tail *auth.NativeMemberRulesTail
				if !errors.As(err, &tail) {
					t.Fatal(err)
				}
				return legacy.TextFromString("System.FormatException: ordinary captured fixture"), nil
			}
			s.Formatting.ToWML.StartIntercept = func(value legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
				starts++
				if !strings.Contains(value.String(), `data-link-key="return"`) || !strings.Contains(value.String(), `class="subtitle"`) {
					t.Fatal("empty section skipped complete body")
				}
				return value, nil
			}
			view, err := s.levelView(context.Background(), nil, page, values)
			if err != nil || starts != 1 || (exceptions == 1) != tc.exception || view.FormattedBody == nil || len(view.Rules.Rows) != 0 || view.Rules.Failure != tc.failure {
				t.Fatal(view, starts, exceptions, err)
			}
			if err := frontend.RenderMemberLevelRules(&bytes.Buffer{}, view); err != nil {
				t.Fatal(err)
			}
			failure := errors.New("ordinary full-body converter failure")
			s.Formatting.ToWML.StartIntercept = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, failure }
			if view, err := s.levelView(context.Background(), nil, page, values); !errors.Is(err, failure) || view.FormattingConfirmed || view.FormattedBody != nil {
				t.Fatal("failed full body was confirmed", view, err)
			}
		})
	}
}

func TestNativeMemberRulesLatestToHtmRunsBeforeBackURLDecodeAndNativeOutput(t *testing.T) {
	s, page, values, _ := nativeRulesTestFrame(t, "1", "backurl=%2Fmyfile.html%3Fsiteid%3D1000%26action%3Dview")
	page.filter = legacy.NativeMemberInputFilter{Manager01: false, Manager04: false}
	view, err := s.timeView(context.Background(), nil, page, values)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(view.Return.URL, "action") || !strings.Contains(view.Return.URL, "view") {
		t.Fatal("latest ToHtm action filter was skipped", view.Return)
	}
	page.filter.Manager01 = true
	manager, err := s.timeView(context.Background(), nil, page, values)
	if err != nil || !strings.Contains(manager.Return.URL, "action") || manager.Return.URL == view.Return.URL {
		t.Fatal("two original ToHtm manager results collapsed", manager.Return, err)
	}
}

func TestNativeMemberRulesPublicMedalHasSharedLifecycleAndNoInventedVisit(t *testing.T) {
	data, err := os.ReadFile("native_member_rules_service.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(data)
	start := strings.Index(source, "func (s NativeMemberRulesService) LoadMemberMedalRulesPage")
	if start < 0 {
		t.Fatal("public medal service absent")
	}
	leaf := source[start:]
	if !strings.Contains(leaf, "s.prepareRules(") || !strings.Contains(leaf, "frontend.RenderMemberMedalRules(") ||
		strings.Contains(leaf, ".Visit(") || strings.Contains(leaf, "ExecContext(") || strings.Contains(leaf, "MedalLifecyclePending") {
		t.Fatal("original shared lifecycle replaced with pending or invented own effects")
	}
}
