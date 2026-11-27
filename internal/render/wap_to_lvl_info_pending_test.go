package render

import (
	"errors"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPToLvlInfoRenderPendingIsNotConfigurationError(t *testing.T) {
	x := legacy.TextFromString
	for _, ver := range []string{"1", "4"} {
		for _, name := range []string{"missing-count", "culture", "site-adapter", "convert", "format", "regular", "int64", "site-default"} {
			t.Run(ver+"/"+name, func(t *testing.T) {
				f, common, chrome := toGroupInfoRenderFixture(t, toGroupInfoRenderCase{Input: map[string]legacy.Text{"ver": x(ver), "http_start": x("/"), "siteid": x("1000")}})
				s := &auth.WAPToLvlInfoState{WAPLoadBodyState: common.WAPLoadBodyState}
				s.Site = &struct{}{}
				p := WAPToLvlInfoRenderSteps{
					WAPMobileAdminRenderSteps: chrome.WAPMobileAdminRenderSteps, URLEncode: chrome.URLEncode,
					SiteText: func(_ any, field string) (legacy.Text, error) {
						if field == "lvlNumer" {
							return x("0_title_level"), nil
						}
						return legacy.Text{}, nil
					},
					Regular:       func(legacy.Text, int32) (int64, error) { return 0, nil },
					CheckStrCount: func(legacy.Text, legacy.Text) (int32, error) { return 0, nil },
				}
				want := auth.ErrWAPToLvlInfoPending
				switch name {
				case "missing-count":
					p.CheckStrCount = nil
				case "culture":
					want = auth.ErrWAPStrCountPending
					p.CheckStrCount = func(legacy.Text, legacy.Text) (int32, error) { return 0, want }
				case "site-adapter":
					want = auth.ErrWAPLoadBodyPending
					read := p.SiteText
					p.SiteText = func(model any, field string) (legacy.Text, error) {
						if field == "lvlNumer" {
							return nil, want
						}
						return read(model, field)
					}
				case "convert":
					want = auth.ErrWAPProfileOnlinePending
					p.ToInt32 = func(legacy.Text) (int32, error) { return 0, want }
				case "format":
					want = legacy.ErrCLRRuleFormatPending
					p.Format = func(legacy.Text, []any) (legacy.Text, error) { return nil, want }
				case "regular":
					p.Regular = nil
				case "int64":
					want = legacy.ErrCLRMembershipFormatPending
					p.Int64Text = func(int64) (legacy.Text, error) { return nil, want }
				case "site-default":
					want = auth.ErrWAPLoadBodyPending
					p.SiteDefault = func(legacy.Text, int32) (legacy.Text, error) { return nil, want }
				}
				ended, err := RenderWAPToLvlInfo(s, p)
				if ended || !errors.Is(err, want) {
					t.Fatalf("pending dependency became configuration output: ended=%v error=%v want=%v", ended, err, want)
				}
				for _, event := range f.events {
					if event.Stage == "vs" || event.Stage == "url-encode" || event.Stage == "down" {
						t.Fatalf("pending branch continued into page tail: %v", f.events)
					}
				}
			})
		}
	}
}
