package httpapp

import (
	"context"
	"html"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// Assemble the entire original regular modern strhtml before ToWML. Stored
// title/level markup can span their separators or rows; no per-cell converter
// runs, no marker is injected into that input, and zero-row errors still convert.
func nativeMemberLevelRawBody(frame NativeMemberRulesFrame, source auth.NativeMemberRulesLevelSection, view frontend.MemberLevelRulesView, exception legacy.Text) (legacy.Text, error) {
	if frame.Site == nil || view.Rewards == nil {
		return nil, ErrNativeMemberRulesFormatting
	}
	body := legacy.Text{}
	text := func(value legacy.Text) { body = append(body, value...) }
	write := func(value string) { text(legacy.TextFromString(value)) }
	write("<div class=\"subtitle\"><b>\u7ecf\u9a8c\u83b7\u53d6:</b><br/></div><div class=\"content\">")
	write("1.\u5728\u7ebf\u4e00\u5206\u949f\u589e\u52a0" + view.MinuteReward + "\u4e2a\u3002<br/>")
	write("2.\u7ad9\u957f\u8bbe\u7f6e\u89c4\u5219:<br/>")
	for _, reward := range []struct {
		label string
		value int64
	}{
		{"\u53d1\u5e16\u5956\u52b1\u6570:", view.Rewards.Post},
		{"\u56de\u5e16\u5956\u52b1\u6570:", view.Rewards.Reply},
		{"\u52a0\u7cbe\u5956\u52b1\u6570:", view.Rewards.Good},
		{"\u7f6e\u9876\u5956\u52b1\u6570:", view.Rewards.Pinned},
		{"\u63a8\u8350\u5956\u52b1:", view.Rewards.Recommend},
	} {
		write(reward.label + strconv.FormatInt(reward.value, 10) + "\u4e2a<br/>")
	}
	write("3.\u7ad9\u957f\u76f4\u63a5\u589e\u52a0\u6216\u5151\u6362\u7b49<br/></div><div class=\"subtitle\"><b>")
	if view.UseMoneyBasis {
		text(frame.Site.SiteMoneyName)
		write("-\u5934\u8854-\u7b49\u7ea7")
	} else {
		write("\u7ecf\u9a8c-\u5934\u8854-\u7b49\u7ea7")
	}
	write("</b><br/></div><div class=\"content\">")
	for _, row := range source.Rows {
		text(row.Markup)
	}
	switch source.Failure {
	case auth.NativeMemberRulesCountMismatch:
		write("\u914d\u7f6e\u51fa\u9519\uff0c\u53c2\u6570\u4e2a\u6570\u4e0d\u4e00\u81f4\uff01<br/>")
	case auth.NativeMemberRulesConfigurationError:
		write("\u7ad9\u957f\u8fd8\u6ca1\u6709\u914d\u7f6e\u6b64\u53c2\u6570\uff0c\u6216\u914d\u7f6e\u9519\u8bef:<br/>----------<br/>")
		text(exception)
	case "":
	default:
		return nil, ErrNativeMemberRulesFormatting
	}
	write("</div><div class=\"mylink\">")
	index := 0
	for i, label := range nativeMemberRulesLinkLabels {
		write("(" + strconv.Itoa(i+1) + ")")
		if i == 2 {
			write(label)
		} else {
			if index >= len(view.Related) {
				return nil, ErrNativeMemberRulesFormatting
			}
			write(nativeMemberLevelRawLink(view.Related[index]))
			index++
		}
		if i == 2 {
			write("<br/>")
		} else {
			write(" ")
		}
	}
	if index != len(view.Related) {
		return nil, ErrNativeMemberRulesFormatting
	}
	write("</div><div class=\"btBox\"><div class=\"bt1\">")
	write(nativeMemberLevelRawLink(view.Return))
	write("<br/></div></div>")
	return body, nil
}

func nativeMemberLevelRawLink(link frontend.RankRulesLink) string {
	key, label := html.EscapeString(link.Key), html.EscapeString(link.Label)
	if link.URL != "" {
		return "<a href=\"" + html.EscapeString(link.URL) + "\" data-link-key=\"" + key + "\">" + label + "</a>"
	}
	return "<span data-link-key=\"" + key + "\" aria-disabled=\"true\" title=\"" + html.EscapeString(link.PendingReason) + "\">" + label + " <small>" + html.EscapeString(link.PendingReason) + "</small></span>"
}

func (f NativeMemberRulesFormatting) levelBody(ctx context.Context, frame NativeMemberRulesFrame, source auth.NativeMemberRulesLevelSection, view frontend.MemberLevelRulesView) (*frontend.BookListFragment, frontend.MemberRulesLevelSection, error) {
	section := frontend.MemberRulesLevelSection{Failure: frontend.MemberRulesFailure(source.Failure)}
	if frame.Display.Ver.String() == "1" || frame.CustomLayout != nil {
		return nil, section, ErrNativeMemberRulesFormatting
	}
	wml, err := f.context(ctx, frame)
	if err != nil {
		return nil, section, err
	}
	exception, err := f.levelException(frame, source)
	if err != nil {
		return nil, section, err
	}
	section.ExceptionText = exception.String()
	for _, row := range source.Rows {
		section.Rows = append(section.Rows, frontend.MemberRulesLevelRow{Range: row.Range.String()})
	}
	raw, err := nativeMemberLevelRawBody(frame, source, view, exception)
	if err != nil {
		return nil, section, err
	}
	// This exact source includes rewards, raw currency, every appended row,
	// reached exception, original navigation and return in one conversion call.
	steps := f.ToWML
	if f.StepBuilder != nil {
		steps, err = f.StepBuilder(ctx, frame)
		if err != nil {
			return nil, section, err
		}
	}
	converted, err := auth.ToWAPWML(raw, wml, steps)
	if err != nil {
		return nil, section, err
	}
	fragment, err := nativeMemberRulesFragment(converted, true)
	if err != nil {
		return nil, section, err
	}
	return fragment, section, nil
}
