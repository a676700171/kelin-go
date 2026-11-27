package frontend

import (
	"errors"
	"html/template"
	"io"
	"net/url"
	"reflect"
	"strings"

	"golang.org/x/net/html"
)

var memberRulesTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/member_rules.html"))

var memberRulesKeys = []string{"money", "time", "level", "medals", "group"}
var memberRulesLabels = []string{
	"\u5145\u503c\u91d1\u5e01\u89c4\u5219", "\u5728\u7ebf\u65f6\u95f4\u89c4\u5219",
	"\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u89c4\u5219", "\u81ea\u52a8\u5956\u52b1\u52cb\u7ae0\u89c4\u5219", "\u7528\u6237\u8eab\u4efd\u7ea7\u522b\u89c4\u5219",
}
var memberRulesPaths = []string{MoneyRulesPath, MemberTimeRulesPath, MemberLevelRulesPath, MemberMedalRulesPath, "/bbs/togroupinfo.html"}

const memberRulesCountMessage = "\u914d\u7f6e\u51fa\u9519\uff0c\u53c2\u6570\u4e2a\u6570\u4e0d\u4e00\u81f4\uff01"
const memberRulesTimeConfigMessage = "\u7ad9\u957f\u8fd8\u6ca1\u6709\u914d\u7f6e\u6b64\u53c2\u6570\uff0c\u6216\u914d\u7f6e\u9519\u8bef\uff01"
const memberRulesLevelConfigPrefix = "\u7ad9\u957f\u8fd8\u6ca1\u6709\u914d\u7f6e\u6b64\u53c2\u6570\uff0c\u6216\u914d\u7f6e\u9519\u8bef:"
const memberRulesMedalConfigMessage = "\u914d\u7f6e\u51fa\u9519\uff0c\u7ad9\u957f\u53ef\u80fd\u8fd8\u6ca1\u6709\u914d\u5236\u6b64\u89c4\u5219\uff01"

type memberRulesRelatedData struct {
	Number         int
	Current, Break bool
	Label          string
	Link           RankRulesLink
}
type memberRulesImageData struct {
	MemberRulesImageSection
	CountMessage, ConfigMessage string
	ConfigBreak                 bool
}
type memberRulesLevelRowData struct {
	Range        string
	Title, Level template.HTML
}
type memberRulesTemplateData struct {
	MemberRulesPage
	Layout                                                                                                                                                               pageLayout
	Kind                                                                                                                                                                 string
	Ready, Text, UseMoneyBasis                                                                                                                                           bool
	MoneyName, MinuteReward                                                                                                                                              string
	Rewards                                                                                                                                                              *MoneyRulesRewards
	Images, MoneyImages, ExperienceImages                                                                                                                                memberRulesImageData
	LevelRows                                                                                                                                                            []memberRulesLevelRowData
	LevelFailure                                                                                                                                                         MemberRulesFailure
	ExceptionText, LevelConfigMessage, CountMessage                                                                                                                      string
	VersionSwitchHTML                                                                                                                                                    template.HTML
	FormattedLevelBodyHTML                                                                                                                                               template.HTML
	RelatedDisplay                                                                                                                                                       []memberRulesRelatedData
	TimeHeading, ExperienceHeading, MoneyMedalSuffix, ExperienceMedalHeading                                                                                             string
	MinutePrefix, MinuteSuffix, RewardHeading, PostLabel, ReplyLabel, GoodLabel, PinnedLabel, RecommendLabel, RewardSuffix, DirectReward, LevelHeading, MoneyLevelSuffix string
}

func memberRulesPageCheck(p MemberRulesPage, current int) error {
	if _, err := newPageLayout(p.PageContext, memberRulesTitle(current, p.Lang)); err != nil {
		return err
	}
	if err := rankRulesText(p.SourceVersion, p.Message, p.SourceError); err != nil {
		return err
	}
	if p.Outcome == RankRulesDenied {
		copy := p
		copy.PageContext, copy.Outcome, copy.Message = PageContext{}, "", ""
		if strings.TrimSpace(p.Message) == "" || !reflect.DeepEqual(copy, MemberRulesPage{}) {
			return errors.New("denied member rules require only actual admission context and message")
		}
		return nil
	}
	if p.Outcome != RankRulesReady || p.Message != "" || p.SourceVersion == "" || !p.FormattingConfirmed {
		return errors.New("member rules require the actual backend-formatted ready projection")
	}
	if p.SourceVersion == "1" {
		if p.VersionSwitch == nil || p.CustomLayout != nil {
			return errors.New("TEXT member rules require original GetVS and no modern custom layout")
		}
		if _, err := memberRulesInlineFragment(p.VersionSwitch, p.PageContext, true); err != nil {
			return err
		}
	} else if p.SourceError != "" || p.VersionSwitch != nil {
		return errors.New("modern member rules must not add TEXT-only ERROR or GetVS")
	}
	if p.Return.Key != "return" || p.Return.Label != "\u8fd4\u56de\u6e90\u6765\u9875" {
		return errors.New("member rules original return control differs")
	}
	if err := rankRulesLink(p.Return, p.PageContext, "", true); err != nil {
		return err
	}
	if len(p.Related) != 4 {
		return errors.New("member rules require all four original related controls")
	}
	index := 0
	for i, key := range memberRulesKeys {
		if i == current {
			continue
		}
		link := p.Related[index]
		index++
		if link.Key != key || link.Label != memberRulesLabels[i] {
			return errors.New("member rules related wording or order differs")
		}
		if err := rankRulesLink(link, p.PageContext, memberRulesPaths[i], false); err != nil {
			return err
		}
		if link.URL == "" {
			continue
		}
		u, _ := url.Parse(link.URL)
		q, err := url.ParseQuery(u.RawQuery)
		if err != nil || p.Return.URL == "" || len(q["backurl"]) != 1 || q.Get("backurl") != p.Return.URL {
			return errors.New("member rules active link must preserve the actual native return target")
		}
		for name, values := range q {
			if (name != "siteid" && name != "backurl") || len(values) != 1 {
				return errors.New("member rules related control added non-original query fields")
			}
		}
	}
	return nil
}

func memberRulesFailureCheck(f MemberRulesFailure, rows int) error {
	switch f {
	case "":
		if rows == 0 {
			return errors.New("successful member rules section requires the original rows")
		}
	case MemberRulesCountMismatch:
		if rows != 0 {
			return errors.New("member rules count mismatch occurs before the original row loop")
		}
	case MemberRulesConfigurationError:
		// A reached exception retains every row appended before it.
	default:
		return errors.New("unknown member rules configuration branch")
	}
	return nil
}

func memberRulesImageCheck(s MemberRulesImageSection) error {
	if err := memberRulesFailureCheck(s.Failure, len(s.Rows)); err != nil {
		return err
	}
	for _, row := range s.Rows {
		if row.Range == "" {
			return errors.New("member rules image range formatter is missing")
		}
		if err := rankRulesText(row.Range, row.Image.URL, row.Image.Alt); err != nil {
			return err
		}
		if strings.ContainsAny(row.Image.URL, "\\\r\n\t") || layoutURLHasLegacyTarget(row.Image.URL) {
			return errors.New("member rules image URL is unsafe or legacy")
		}
		u, err := url.Parse(row.Image.URL)
		if err != nil || u.User != nil || u.Opaque != "" || u.Fragment != "" || strings.HasPrefix(row.Image.URL, "//") ||
			(u.Scheme == "" && u.Host != "") || (u.Scheme != "" && ((u.Scheme != "http" && u.Scheme != "https") || u.Host == "")) {
			return errors.New("member rules image must preserve a safe actual asset URL")
		}
	}
	return nil
}

func memberRulesInlineFragment(f *BookListFragment, p PageContext, links bool) (template.HTML, error) {
	value, err := rankRulesInlineFragment(f, p, links)
	if err != nil {
		return "", err
	}
	z := html.NewTokenizer(strings.NewReader(string(value)))
	for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		token := z.Token()
		for _, attr := range token.Attr {
			if strings.HasPrefix(attr.Key, "on") || attr.Key == "srcdoc" || attr.Key == "formaction" || attr.Key == "srcset" {
				return "", errors.New("member rules inline fragment contains an executable attribute")
			}
			if attr.Key == "style" {
				if err := ValidateNativeInlineCSS(attr.Val); err != nil {
					return "", err
				}
			}
			if token.Data == "img" && attr.Key == "src" {
				if err := memberRulesImageCheck(MemberRulesImageSection{Rows: []MemberRulesImageRow{{Range: "fragment", Image: MemberRulesImage{URL: attr.Val}}}}); err != nil {
					return "", err
				}
			}
		}
	}
	if z.Err() != io.EOF {
		return "", z.Err()
	}
	return value, nil
}

func ValidateMemberTimeRulesView(v MemberTimeRulesView) error {
	if err := memberRulesPageCheck(v.MemberRulesPage, 1); err != nil {
		return err
	}
	if v.Outcome == RankRulesDenied {
		if !reflect.DeepEqual(v.Rules, MemberRulesImageSection{}) {
			return errors.New("denied time rules carry section data")
		}
		return nil
	}
	return memberRulesImageCheck(v.Rules)
}

func ValidateMemberLevelRulesView(v MemberLevelRulesView) error {
	if err := memberRulesPageCheck(v.MemberRulesPage, 2); err != nil {
		return err
	}
	if v.Outcome == RankRulesDenied {
		copy := v
		copy.MemberRulesPage = MemberRulesPage{}
		if !reflect.DeepEqual(copy, MemberLevelRulesView{}) {
			return errors.New("denied level rules carry reward or row data")
		}
		return nil
	}
	if err := rankRulesText(v.MoneyName, v.MinuteReward, v.Rules.ExceptionText); err != nil {
		return err
	}
	if v.Rewards == nil || v.MinuteReward == "" {
		return errors.New("level rules require actual minute and five reward results")
	}
	if err := memberRulesFailureCheck(v.Rules.Failure, len(v.Rules.Rows)); err != nil {
		return err
	}
	modernException := v.SourceVersion != "1" && v.Rules.Failure == MemberRulesConfigurationError
	if modernException != (v.Rules.ExceptionText != "") {
		return errors.New("modern level exception must retain its actual formatted Exception.ToString text only in the original catch")
	}
	if v.FormattedBody != nil {
		if _, err := memberRulesFormattedLevelBody(v); err != nil {
			return err
		}
	}
	for _, row := range v.Rules.Rows {
		if row.Range == "" {
			return errors.New("level rules require the original range")
		}
		if err := rankRulesText(row.Range); err != nil {
			return err
		}
		if v.FormattedBody != nil {
			if row.Title != nil || row.Level != nil {
				return errors.New("whole-body level rules cannot carry independently converted columns")
			}
			continue
		}
		if row.Title == nil || row.Level == nil {
			return errors.New("level rules require both typed inline columns")
		}
		if _, err := memberRulesInlineFragment(row.Title, v.PageContext, false); err != nil {
			return err
		}
		if _, err := memberRulesInlineFragment(row.Level, v.PageContext, false); err != nil {
			return err
		}
	}
	return nil
}

func ValidateMemberMedalRulesView(v MemberMedalRulesView) error {
	if err := memberRulesPageCheck(v.MemberRulesPage, 3); err != nil {
		return err
	}
	if v.Outcome == RankRulesDenied {
		copy := v
		copy.MemberRulesPage = MemberRulesPage{}
		if !reflect.DeepEqual(copy, MemberMedalRulesView{}) {
			return errors.New("denied medal rules carry currency or section data")
		}
		return nil
	}
	if err := rankRulesText(v.MoneyName); err != nil {
		return err
	}
	if err := memberRulesImageCheck(v.MoneyRules); err != nil {
		return err
	}
	return memberRulesImageCheck(v.ExperienceRules)
}

func memberRulesTitle(current int, lang string) string {
	if lang == "0" || lang == "1" {
		return memberRulesLabels[current]
	}
	if current == 2 {
		return "ExpR "
	}
	return "Time online "
}

func memberRulesCloneFragment(f *BookListFragment) *BookListFragment {
	if f == nil {
		return nil
	}
	copy := *f
	if f.Values != nil {
		copy.Values = make(map[string]string, len(f.Values))
		for k, v := range f.Values {
			copy.Values[k] = v
		}
	}
	return &copy
}

func memberRulesClonePage(p MemberRulesPage) MemberRulesPage {
	p.PageContext = ClonePageContext(p.PageContext)
	p.Related = append([]RankRulesLink(nil), p.Related...)
	p.VersionSwitch = memberRulesCloneFragment(p.VersionSwitch)
	if p.CustomLayout != nil {
		copy := *p.CustomLayout
		p.CustomLayout = &copy
	}
	return p
}

func memberRulesData(p MemberRulesPage, current int) (memberRulesTemplateData, error) {
	if p.Outcome == RankRulesDenied {
		var err error
		p.PageContext, err = nativeDeniedPageContext(p.PageContext)
		if err != nil {
			return memberRulesTemplateData{}, err
		}
	}
	layout, err := newPageLayout(p.PageContext, memberRulesTitle(current, p.Lang))
	if err != nil {
		return memberRulesTemplateData{}, err
	}
	d := memberRulesTemplateData{MemberRulesPage: p, Layout: layout, Ready: p.Outcome == RankRulesReady, Text: p.SourceVersion == "1",
		CountMessage: memberRulesCountMessage, TimeHeading: "\u5728\u7ebf\u65f6\u95f4(\u5929)\u89c4\u5219\uff1a", ExperienceHeading: "\u7ecf\u9a8c\u83b7\u53d6:",
		MoneyMedalSuffix: "\u81ea\u52a8\u5956\u52b1\u52cb\u7ae0\u89c4\u5219\uff1a", ExperienceMedalHeading: "\u6309\u7ecf\u9a8c\u81ea\u52a8\u5956\u52b1\u52cb\u7ae0\u89c4\u5219\uff1a",
		MinutePrefix: "1.\u5728\u7ebf\u4e00\u5206\u949f\u589e\u52a0", MinuteSuffix: "\u4e2a\u3002", RewardHeading: "2.\u7ad9\u957f\u8bbe\u7f6e\u89c4\u5219:",
		PostLabel: "\u53d1\u5e16\u5956\u52b1\u6570:", ReplyLabel: "\u56de\u5e16\u5956\u52b1\u6570:", GoodLabel: "\u52a0\u7cbe\u5956\u52b1\u6570:", PinnedLabel: "\u7f6e\u9876\u5956\u52b1\u6570:", RecommendLabel: "\u63a8\u8350\u5956\u52b1:", RewardSuffix: "\u4e2a",
		DirectReward: "3.\u7ad9\u957f\u76f4\u63a5\u589e\u52a0\u6216\u5151\u6362\u7b49", LevelHeading: "\u7ecf\u9a8c-\u5934\u8854-\u7b49\u7ea7", MoneyLevelSuffix: "-\u5934\u8854-\u7b49\u7ea7"}
	if d.Text {
		d.VersionSwitchHTML, err = memberRulesInlineFragment(p.VersionSwitch, p.PageContext, true)
		if err != nil {
			return d, err
		}
	}
	index := 0
	for i, label := range memberRulesLabels {
		item := memberRulesRelatedData{Number: i + 1, Current: i == current, Break: d.Text || current != 2 || i == 2, Label: label}
		if !item.Current && d.Ready {
			item.Link = p.Related[index]
			index++
		}
		d.RelatedDisplay = append(d.RelatedDisplay, item)
	}
	return d, nil
}

func memberRulesWrite(w io.Writer, d memberRulesTemplateData) error {
	base := memberRulesTemplate
	if d.CustomLayout != nil {
		var err error
		base, err = rankRulesResponseEndTemplate(base)
		if err != nil {
			return err
		}
	}
	return renderNativeLayout(w, base, "member_rules.html", d.CustomLayout, nativeLayoutData{Layout: d.Layout, Page: d})
}

func RenderMemberTimeRules(w io.Writer, v MemberTimeRulesView) error {
	v.MemberRulesPage = memberRulesClonePage(v.MemberRulesPage)
	v.Rules.Rows = append([]MemberRulesImageRow(nil), v.Rules.Rows...)
	if err := ValidateMemberTimeRulesView(v); err != nil {
		return err
	}
	d, err := memberRulesData(v.MemberRulesPage, 1)
	if err != nil {
		return err
	}
	d.Kind = "time"
	d.Images = memberRulesImageData{MemberRulesImageSection: v.Rules, CountMessage: memberRulesCountMessage, ConfigMessage: memberRulesTimeConfigMessage}
	return memberRulesWrite(w, d)
}

func RenderMemberLevelRules(w io.Writer, v MemberLevelRulesView) error {
	v.MemberRulesPage = memberRulesClonePage(v.MemberRulesPage)
	v.Rules.Rows = append([]MemberRulesLevelRow(nil), v.Rules.Rows...)
	for i := range v.Rules.Rows {
		v.Rules.Rows[i].Title = memberRulesCloneFragment(v.Rules.Rows[i].Title)
		v.Rules.Rows[i].Level = memberRulesCloneFragment(v.Rules.Rows[i].Level)
	}
	if v.Rewards != nil {
		copy := *v.Rewards
		v.Rewards = &copy
	}
	v.FormattedBody = memberRulesCloneFragment(v.FormattedBody)
	if err := ValidateMemberLevelRulesView(v); err != nil {
		return err
	}
	d, err := memberRulesData(v.MemberRulesPage, 2)
	if err != nil {
		return err
	}
	d.Kind, d.MoneyName, d.MinuteReward, d.UseMoneyBasis, d.Rewards = "level", v.MoneyName, v.MinuteReward, v.UseMoneyBasis, v.Rewards
	d.LevelFailure, d.ExceptionText, d.LevelConfigMessage = v.Rules.Failure, v.Rules.ExceptionText, memberRulesLevelConfigPrefix
	if d.Text {
		d.LevelConfigMessage = memberRulesTimeConfigMessage
	}
	if v.FormattedBody != nil {
		d.FormattedLevelBodyHTML, err = memberRulesFormattedLevelBody(v)
		if err != nil {
			return err
		}
		return memberRulesWrite(w, d)
	}
	for _, row := range v.Rules.Rows {
		title, err := memberRulesInlineFragment(row.Title, v.PageContext, false)
		if err != nil {
			return err
		}
		level, err := memberRulesInlineFragment(row.Level, v.PageContext, false)
		if err != nil {
			return err
		}
		d.LevelRows = append(d.LevelRows, memberRulesLevelRowData{Range: row.Range, Title: title, Level: level})
	}
	return memberRulesWrite(w, d)
}

func RenderMemberMedalRules(w io.Writer, v MemberMedalRulesView) error {
	v.MemberRulesPage = memberRulesClonePage(v.MemberRulesPage)
	v.MoneyRules.Rows = append([]MemberRulesImageRow(nil), v.MoneyRules.Rows...)
	v.ExperienceRules.Rows = append([]MemberRulesImageRow(nil), v.ExperienceRules.Rows...)
	if err := ValidateMemberMedalRulesView(v); err != nil {
		return err
	}
	d, err := memberRulesData(v.MemberRulesPage, 3)
	if err != nil {
		return err
	}
	d.Kind, d.MoneyName = "medals", v.MoneyName
	d.MoneyImages = memberRulesImageData{MemberRulesImageSection: v.MoneyRules, CountMessage: memberRulesCountMessage, ConfigMessage: memberRulesMedalConfigMessage, ConfigBreak: true}
	d.ExperienceImages = memberRulesImageData{MemberRulesImageSection: v.ExperienceRules, CountMessage: memberRulesCountMessage, ConfigMessage: memberRulesMedalConfigMessage, ConfigBreak: true}
	return memberRulesWrite(w, d)
}
