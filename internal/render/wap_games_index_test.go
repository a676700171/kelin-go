package render

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func gamesRenderFixture() (*auth.WAPGamesIndexState, WAPGamesIndexRenderSteps, *string, *[]string) {
	x := legacy.TextFromString
	rank, p, out, events := rankRenderFixture()
	s := auth.NewWAPGamesIndexState(x("instance"))
	s.WAPLoadBodyState = rank.WAPLoadBodyState
	s.Class.SiteImg, s.Class.Introduce, s.Class.DownTip = x("NetImages/no.gif"), x("INTRO"), x("TIP")
	s.Class.ParentID = 7
	s.Ad.SecondShowTop, s.Ad.SecondShowDown = x("ADTOP"), x("ADBOTTOM")
	s.ERROR = x("ERROR")
	rp := WAPGamesIndexRenderSteps{WAPMobileAdminRenderSteps: p.WAPMobileAdminRenderSteps, ReferenceTemplate: true}
	rp.WEB = func(legacy.Text) (legacy.Text, error) { t := errors.New("unexpected WEB"); return nil, t }
	rp.IsCheckManager = func(allow, admin legacy.Text) (bool, error) {
		*events = append(*events, "manager:"+allow.String()+":"+admin.String())
		return false, nil
	}
	return s, rp, out, events
}

func TestWAPGamesIndexRender20261111(t *testing.T) {
	for _, mode := range []string{"html", "admin", "wml"} {
		t.Run(mode, func(t *testing.T) {
			s, p, out, events := gamesRenderFixture()
			if mode == "wml" {
				s.Ver = legacy.TextFromString("1")
			}
			calls := []string{}
			p.TodayState = func(game, kind string) (legacy.Text, error) {
				calls = append(calls, game+":"+kind)
				return legacy.TextFromString(kind), nil
			}
			p.IsCheckManager = func(allow, admin legacy.Text) (bool, error) {
				if allow.String() != "|00|01|" || admin.String() != "" {
					t.Fatal(allow, admin)
				}
				*events = append(*events, "manager")
				return mode == "admin", nil
			}
			ended, err := RenderWAPGamesIndex(s, p)
			if ended || err != nil {
				t.Fatal(ended, err)
			}
			var want []string
			for _, name := range []string{"waBao", "happyTen", "stone", "touzi", "apple", "quankun", "chuiniu", "war", "lucky28", "shoot", "horse", "egg"} {
				want = append(want, name+":1", name+":2")
			}
			if !reflect.DeepEqual(calls, want) {
				t.Fatal(calls, want)
			}
			if strings.Count(*out, "alt=\"PIC\"") != 13 || strings.Count(*out, "<a href=") != 24 || strings.Count(*out, "coins") != 12 || !strings.HasPrefix(*out, "TOP") || !strings.HasSuffix(*out, "ERRORDOWN") {
				t.Fatal(*out)
			}
			for _, fragment := range []string{"wabao/wabao.gif", "happyten/10.gif", "stone/st.gif", "touzi/sz.gif", "apple/apple.gif", "quankun/qkb.gif", "chuiniu/dh.gif", "war/jt.gif", "lucky28/luck28.gif", "shoot/ball.gif", "horse/2.gif", "egg/egg.gif", "/netImages/jz.gif", "touserid=", "wapindex.aspx?siteid=1000&amp;classid=7", "wapindex.aspx?siteid=1000&amp;classid=0"} {
				if !strings.Contains(*out, fragment) {
					t.Fatal(fragment, *out)
				}
			}
			if strings.Contains(*out, "sid=sid-value") != (mode != "wml") || strings.Count(*out, "sid=sid-value") > 1 {
				t.Fatal("SID", *out)
			}
			if mode == "wml" {
				if strings.Count(*out, "--------<br/>") != 12 || strings.Contains(*out, "class=\"line") || strings.Contains(strings.Join(*events, ","), "manager") || strings.Count(strings.Join(*events, ","), "vs") != 1 {
					t.Fatal(*out, *events)
				}
			} else {
				rows := regexp.MustCompile(`<div class="line([12])">`).FindAllStringSubmatch(*out, -1)
				lines := []int{1, 2, 2, 1, 2, 1, 2, 1, 2, 1, 2, 1, 2}
				if len(rows) != len(lines) {
					t.Fatal(rows)
				}
				for i, line := range lines {
					if rows[i][1] != fmt.Sprint(line) {
						t.Fatal(rows)
					}
				}
				if strings.Contains(strings.Join(*events, ","), "vs") || strings.Count(strings.Join(*events, ","), "manager") != 1 || strings.Contains(*out, "class=\"tip\"") != (mode == "admin") {
					t.Fatal(*out, *events)
				}
			}
			if strings.Count(strings.Join(*events, ","), "write") != 4 || strings.Count(strings.Join(*events, ","), "convert") != 1 {
				t.Fatal(*events)
			}
		})
	}
}

func TestWAPGamesIndexRenderFailures20261111(t *testing.T) {
	for _, mode := range []string{"ad-null", "site-null", "config-null", "F"} {
		t.Run(mode, func(t *testing.T) {
			s, p, out, _ := gamesRenderFixture()
			switch mode {
			case "ad-null":
				s.Ad = nil
			case "site-null":
				s.Site = nil
			case "config-null":
				s.ConfigList = []*auth.WAPGamesConfigModel{nil}
			case "F":
				p.ReferenceTemplate = false
			}
			ended, err := RenderWAPGamesIndex(s, p)
			if ended || err == nil {
				t.Fatal(ended, err)
			}
			if mode == "F" {
				if !errors.Is(err, auth.ErrWAPGamesIndexPending) || *out != "" {
					t.Fatal(err, *out)
				}
			} else if *out != "TOP" {
				t.Fatal("original written prefix", err, *out)
			}
		})
	}
}
