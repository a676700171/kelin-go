package render

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func referenceTailFixture() (*auth.WAPBookViewState, WAPReferenceBookViewTailSteps, *[]string) {
	s, _ := referenceContentFixture()
	x := legacy.TextFromString
	*s.HTML = x("PREFIX<!--web--><body/>")
	s.Ad.ThreeShowDown, s.DownLink, s.ERROR = x("<ad/>"), x(""), x("<error/>")
	trace := []string{}
	p := WAPReferenceBookViewTailSteps{Common: WAPBookViewTailRenderSteps{
		Web: x(""),
		IndexOf: func(value, needle legacy.Text) (int, error) {
			trace = append(trace, "index:"+needle.String())
			for i := 0; i+len(needle) <= len(value); i++ {
				if slices.Equal(value[i:i+len(needle)], needle) {
					return i, nil
				}
			}
			return -1, nil
		},
		Clear: func() error { trace = append(trace, "clear"); return nil },
		Response: func() (func(legacy.Text) error, error) {
			trace = append(trace, "response")
			return func(value legacy.Text) error { trace = append(trace, "write:"+value.String()); return nil }, nil
		},
		Convert: func(value legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
			trace = append(trace, "convert")
			return value, nil
		},
		End:   func() error { trace = append(trace, "end"); return nil },
		GetVS: func(*auth.WAPWMLContext) (legacy.Text, error) { trace = append(trace, "vs"); return x("<vs/>"), nil },
		Down: func(*auth.WAPWMLContext) (legacy.Text, error) {
			trace = append(trace, "down")
			return x("<down/>"), nil
		},
		Write: func(value legacy.Text) error { trace = append(trace, "literal:"+value.String()); return nil },
	}, Rewrite: func() (legacy.Text, error) { trace = append(trace, "rewrite"); return x("0"), nil }}
	return s, p, &trace
}

const referenceTailScript = "\n<script type=\"text/javascript\"> \n" +
	"document.getElementById(\"myfilejb\").onclick = function(){myfileShow(\"Money\")}; \n" +
	"document.getElementById(\"bbsviewdata\").onclick = function(){myfileShow(\"bbsviewinfo\")}; \n" +
	"function myfileShow(id){ \nvar oRmb = document.getElementById(id); \n" +
	"if(oRmb.className.indexOf(\"show\") > -1){ \noRmb.className = oRmb.className.replace(\" show\", \"\"); \n" +
	"}else{ \n oRmb.className += \" show\"; \n} \n} \n</script> \n"

func TestWAPReferenceBookViewTailHTMLExactAndRewrite(t *testing.T) {
	for _, rewrite := range []string{"0", "1"} {
		s, p, trace := referenceTailFixture()
		p.Rewrite = func() (legacy.Text, error) {
			*trace = append(*trace, "rewrite")
			return legacy.TextFromString(rewrite), nil
		}
		links := `<a href="/root/bbs/book_list.aspx?siteid=1000&amp;classid=873&amp;page=1">` + "\u8fd4\u56de\u4e0a\u7ea7</a> " + `<a href="/root/wapindex.aspx?siteid=1000&amp;classid=0">` + "\u8fd4\u56de\u9996\u9875</a>"
		if rewrite == "1" {
			links = `<a href="/root/bbslist-873-1.html?action=class">` + "\u8fd4\u56de\u4e0a\u7ea7</a> " + `<a href="/root/wapindex-1000-0.html">` + "\u8fd4\u56de\u9996\u9875</a>"
		}
		want := `PREFIX<!--web--><body/><ad/><div class="btBox"><div class="bt2">` + links + `</div></div><vs/>` + referenceTailScript + `<error/>`
		ended, err := AppendWAPReferenceBookViewTail(s, p)
		if err != nil || ended || s.HTML.String() != want || !reflect.DeepEqual(*trace, []string{"rewrite", "vs", "response", "convert", "write:" + want, "response", "down", "write:<down/>"}) {
			t.Fatal(rewrite, err, ended, s.HTML.String(), *trace)
		}
	}
}

func TestWAPReferenceBookViewTailWEBMarkerReplacementAndTermination(t *testing.T) {
	s, p, trace := referenceTailFixture()
	p.Common.Web = legacy.TextFromString("<web>[view]/[view]</web>")
	p.Rewrite = nil
	p.Common.GetVS = nil
	p.Common.Down = nil
	before := slices.Clone(*s.HTML)
	ended, err := AppendWAPReferenceBookViewTail(s, p)
	if err != nil || !ended || !slices.Equal(before, *s.HTML) || !reflect.DeepEqual(*trace, []string{"index:<!--web-->", "clear", "response", "convert", "write:<web><!--web--><body/>/<!--web--><body/></web>", "end"}) {
		t.Fatal(err, ended, *trace)
	}
	// Even a missing marker must fail before Clear and retain the output prefix.
	s, p, trace = referenceTailFixture()
	*s.HTML = legacy.TextFromString(`<div class="subtitle">old marker</div>`)
	p.Common.Web = legacy.TextFromString("[view]")
	ended, err = AppendWAPReferenceBookViewTail(s, p)
	if ended || err == nil || err.Error() != "System.ArgumentOutOfRangeException" || !reflect.DeepEqual(*trace, []string{"index:<!--web-->"}) {
		t.Fatal(err, ended, *trace)
	}
}

func TestWAPReferenceBookViewTailReachedDependenciesAndFailures(t *testing.T) {
	s, p, trace := referenceTailFixture()
	s.DownLink = legacy.TextFromString("<custom/>")
	p.Rewrite = nil
	if ended, err := AppendWAPReferenceBookViewTail(s, p); err != nil || ended || strings.Contains(s.HTML.String(), "btBox") || (*trace)[0] != "vs" {
		t.Fatal(err, *trace)
	}
	stop := errors.New("stop")
	for _, name := range []string{"rewrite", "vs", "response", "convert", "write", "down", "clear", "index", "end"} {
		t.Run(name, func(t *testing.T) {
			s, p, trace := referenceTailFixture()
			switch name {
			case "rewrite":
				p.Rewrite = func() (legacy.Text, error) { return nil, stop }
			case "vs":
				p.Common.GetVS = func(*auth.WAPWMLContext) (legacy.Text, error) { return nil, stop }
			case "response":
				p.Common.Response = func() (func(legacy.Text) error, error) { return nil, stop }
			case "convert":
				p.Common.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, stop }
			case "write":
				p.Common.Response = func() (func(legacy.Text) error, error) { return func(legacy.Text) error { return stop }, nil }
			case "down":
				p.Common.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { return nil, stop }
			case "clear":
				p.Common.Web = legacy.TextFromString("[view]")
				p.Common.Clear = func() error { return stop }
			case "index":
				p.Common.Web = legacy.TextFromString("[view]")
				p.Common.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return 0, stop }
			case "end":
				p.Common.Web = legacy.TextFromString("[view]")
				p.Common.End = func() error { return stop }
			}
			ended, err := AppendWAPReferenceBookViewTail(s, p)
			if !errors.Is(err, stop) || ended != (name == "end") {
				t.Fatal(err, ended, *trace)
			}
			if name == "rewrite" && s.HTML.String() != `PREFIX<!--web--><body/><ad/><div class="btBox"><div class="bt2">` {
				t.Fatal(s.HTML.String())
			}
		})
	}
	for _, name := range []string{"rewrite", "vs", "convert", "down", "clear", "index", "end"} {
		s, p, _ := referenceTailFixture()
		switch name {
		case "rewrite":
			p.Rewrite = nil
		case "vs":
			p.Common.GetVS = nil
		case "convert":
			p.Common.Convert = nil
		case "down":
			p.Common.Down = nil
		case "clear":
			p.Common.Web = legacy.TextFromString("[view]")
			p.Common.Clear = nil
		case "index":
			p.Common.Web = legacy.TextFromString("[view]")
			p.Common.IndexOf = nil
		case "end":
			p.Common.Web = legacy.TextFromString("[view]")
			p.Common.End = nil
		}
		if _, err := AppendWAPReferenceBookViewTail(s, p); !errors.Is(err, auth.ErrWAPBookViewPending) {
			t.Fatal(name, err)
		}
	}
}

func TestWAPReferenceBookViewTailLiveBuilderAndUTF16(t *testing.T) {
	s, p, trace := referenceTailFixture()
	old, next := s.HTML, legacy.TextFromString("NEXT")
	p.Common.GetVS = func(*auth.WAPWMLContext) (legacy.Text, error) {
		s.HTML = &next
		s.ERROR = legacy.Text{0xd800}
		return legacy.TextFromString("<vs/>"), nil
	}
	p.Common.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		if !slices.Contains(v, uint16(0xd800)) || strings.Contains(v.String(), "<vs/>") {
			t.Fatal(v)
		}
		*trace = append(*trace, "convert")
		return v, nil
	}
	if ended, err := AppendWAPReferenceBookViewTail(s, p); err != nil || ended || !strings.HasSuffix(old.String(), "<vs/>") || !strings.HasPrefix(next.String(), "NEXT\n<script") {
		t.Fatal(err, old.String(), next.String())
	}
	s, p, _ = referenceTailFixture()
	p.Common.Web = legacy.Text{0xd800, '[', 'v', 'i', 'e', 'w', ']', 0xdc00}
	p.Common.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		if v[0] != 0xd800 || v[len(v)-1] != 0xdc00 {
			t.Fatal(v)
		}
		return v, nil
	}
	if ended, err := AppendWAPReferenceBookViewTail(s, p); err != nil || !ended {
		t.Fatal(err, ended)
	}
}
