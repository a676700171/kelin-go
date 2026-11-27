package auth

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type replyAddContractProbe struct {
	session any
	model   *WAPBBSReplyModel
	order   []string
}

func replyAddContractFixture(t *testing.T) (*WAPBookReplyState, WAPBookReplyAddSteps, *replyAddContractProbe) {
	t.Helper()
	text := legacy.TextFromString
	s, err := NewWAPBookReplyState(func(name legacy.Text) (legacy.Text, error) {
		if name.String() == "InstanceName" {
			return text("instance-A"), nil
		}
		return text("0"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.UserID, s.ClassID, s.ID = text("1000"), text("7"), text("42"), text("101")
	s.Nickname, s.HTTPStart = text("member"), text("/")
	s.Class = &WAPClassModel{SmallImg: text(strings.Repeat("0|", 27))}
	s.Site, s.User, s.BLL = NewWAPUserModel(), NewWAPUserModel(), &struct{ name string }{"saved-main"}
	s.Book = &WAPBBSModel{ID: 101, BookClassID: 42, BookRe: 1, IsDown: 2, BookTitle: text("post")}
	probe := &replyAddContractProbe{}
	session := &struct{}{}
	p := WAPBookReplyAddSteps{
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			if key.String() == "content" {
				return text("reply"), nil
			}
			return text(""), nil
		},
		SiteDefault: func(legacy.Text, int32) (legacy.Text, error) { return text("0"), nil },
		IndexOf:     func(legacy.Text, legacy.Text) (int, error) { return -1, nil },
		Now:         func() (legacy.CLRDateTimeValue, error) { return legacy.CLRDateTimeValue{}, nil },
		Session:     func() (any, error) { return session, nil },
		SessionGet:  func(any, legacy.Text) (any, error) { return probe.session, nil },
		SessionSet: func(owner any, key, value legacy.Text) error {
			if owner != session || !textEqual(key, "content") {
				t.Fatal("wrong saved Session receiver/key")
			}
			probe.session = slices.Clone(value)
			return nil
		},
		IsLogin:     func(legacy.Text, legacy.Text) error { return nil },
		IPTime:      func(int64) (bool, error) { return false, nil },
		LockUser:    func(legacy.Text, legacy.Text, legacy.Text) (int64, error) { return -1, nil },
		NewReplyBLL: func(legacy.Text) (any, error) { return &struct{}{}, nil },
		GetShowImg:  func(title, _, _ legacy.Text) (legacy.Text, error) { return title, nil },
		ExceptionString: func(err error) (legacy.Text, error) {
			probe.order = append(probe.order, "catch")
			return text(err.Error()), nil
		},
		ErrorToString: func(value legacy.Text) (legacy.Text, error) { return value, nil },
	}
	p.Add = func(_ any, model *WAPBBSReplyModel) (int64, error) {
		probe.model = model
		probe.order = append(probe.order, "insert")
		return 0, nil
	}
	p.UpdateSQL = func(_ any, sql legacy.Text) (int64, error) {
		if strings.HasPrefix(sql.String(), "update [wap_bbs]") {
			probe.order = append(probe.order, "post")
		} else if strings.HasPrefix(sql.String(), "update [user]") {
			probe.order = append(probe.order, "user")
		} else {
			t.Fatal("unexpected SQL", sql.String())
		}
		return 0, nil
	}
	p.ClearCache = func(key legacy.Text) error {
		if !textEqual(key, "bbsRe1000101") {
			t.Fatal("cache key changed", key)
		}
		probe.order = append(probe.order, "cache")
		return nil
	}
	p.Visit = func(legacy.Text) error { probe.order = append(probe.order, "visit"); return nil }
	p.ShowClass = func(*WAPBookReplyState) error { probe.order = append(probe.order, "showclass"); return nil }
	return s, p, probe
}

func TestWAPBookReplyAddContractIndependentSequence(t *testing.T) {
	s, p, probe := replyAddContractFixture(t)
	if err := LoadWAPBookReplyAdd(s, p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(probe.order, []string{"insert", "post", "user", "cache", "visit", "showclass"}) ||
		!textEqual(s.INFO, "OK") || len(s.ERROR) != 0 || s.Book.BookRe != 2 || !textEqual(probe.session.(legacy.Text), "reply") {
		t.Fatal("independent sequence/zero affected rows/ignored Add result changed", probe.order, s.INFO, s.ERROR, s.Book.BookRe)
	}
}

func TestWAPBookReplyAddContractMissingContinuationBeforeInsert(t *testing.T) {
	for _, name := range []string{"constructor", "add", "update", "cache", "visit", "showclass"} {
		t.Run(name, func(t *testing.T) {
			s, p, probe := replyAddContractFixture(t)
			switch name {
			case "constructor":
				p.NewReplyBLL = nil
			case "add":
				p.Add = nil
			case "update":
				p.UpdateSQL = nil
			case "cache":
				p.ClearCache = nil
			case "visit":
				p.Visit = nil
			case "showclass":
				p.ShowClass = nil
			}
			if err := LoadWAPBookReplyAdd(s, p); !errors.Is(err, ErrWAPBookReplyPending) {
				t.Fatal("missing port dependency disguised as original success/error", err)
			}
			if len(probe.order) != 0 || probe.model != nil || len(s.ERROR) != 0 || !textEqual(probe.session.(legacy.Text), "reply") {
				t.Fatal("missing continuation attempted INSERT or lost prior Session", probe.order, s.ERROR)
			}
		})
	}
}

func TestWAPBookReplyAddContractFailedCommandKeepsPriorState(t *testing.T) {
	for _, fail := range []string{"insert", "post", "user", "cache", "visit", "showclass"} {
		t.Run(fail, func(t *testing.T) {
			s, p, probe := replyAddContractFixture(t)
			failure := errors.New("failure at " + fail)
			p.Observe = func(e *WAPBookReplyEvent) error {
				stage := map[string]string{"insert": "reply-add", "post": "write-sql", "user": "write-sql", "cache": "clear-cache", "visit": "visit", "showclass": "showclass"}[fail]
				if e.Stage != stage+"-completed" {
					return nil
				}
				if (fail == "post" && e.Offset != 0x04e9) || (fail == "user" && e.Offset != 0x173b) {
					return nil
				}
				return failure
			}
			if err := LoadWAPBookReplyAdd(s, p); err != nil {
				t.Fatal(err)
			}
			if !textEqual(s.ERROR, failure.Error()) || !textEqual(probe.session.(legacy.Text), "reply") || probe.model == nil {
				t.Fatal("original catch rolled back completed state", s.ERROR, probe.session)
			}
			wantRe := int64(1)
			if fail == "cache" || fail == "visit" || fail == "showclass" {
				wantRe = 2
			}
			wantInfo := ""
			if fail == "visit" || fail == "showclass" {
				wantInfo = "OK"
			}
			if s.Book.BookRe != wantRe || !textEqual(s.INFO, wantInfo) || probe.order[len(probe.order)-1] != "catch" {
				t.Fatal("failure advanced/reverted later mutations", probe.order, s.Book.BookRe, s.INFO)
			}
		})
	}
}

func TestWAPBookReplyAddContractPendingAndEndBypassCatch(t *testing.T) {
	terminal := errors.New("response ended")
	for _, failure := range []error{ErrWAPBBSReplyAddPending, terminal} {
		t.Run(failure.Error(), func(t *testing.T) {
			s, p, probe := replyAddContractFixture(t)
			p.IsPending = func(err error) bool { return errors.Is(err, terminal) }
			p.Add = func(any, *WAPBBSReplyModel) (int64, error) { return 0, fmt.Errorf("wrapped: %w", failure) }
			if err := LoadWAPBookReplyAdd(s, p); !errors.Is(err, failure) {
				t.Fatal("pending/transport termination swallowed", err)
			}
			if len(s.ERROR) != 0 || len(probe.order) != 0 || !textEqual(probe.session.(legacy.Text), "reply") {
				t.Fatal("pending reached catch/continuation", probe.order, s.ERROR)
			}
		})
	}
}

func TestWAPBookReplyAddContractCapturedMainReceiver(t *testing.T) {
	s, p, _ := replyAddContractFixture(t)
	old, replacement := s.BLL, &struct{ name string }{"new-main"}
	p.Observe = func(e *WAPBookReplyEvent) error {
		if e.Stage == "parse" && e.Offset == 0x04d7 {
			s.BLL = replacement
		}
		return nil
	}
	calls := 0
	p.UpdateSQL = func(receiver any, _ legacy.Text) (int64, error) {
		want := old
		if calls > 0 {
			want = replacement
		}
		if receiver != want {
			t.Fatal("MainBLL evaluated after SQL parameters")
		}
		calls++
		return 0, nil
	}
	if err := LoadWAPBookReplyAdd(s, p); err != nil || calls != 2 {
		t.Fatal("saved receiver sequence", err, calls)
	}
}

func TestWAPBookReplyAddContractCapturedConstructorArgument(t *testing.T) {
	s, p, _ := replyAddContractFixture(t)
	p.Observe = func(e *WAPBookReplyEvent) error {
		if e.Stage == "reply-bll-new" {
			s.InstanceName = legacy.TextFromString("instance-B")
		}
		return nil
	}
	p.NewReplyBLL = func(instance legacy.Text) (any, error) {
		if !textEqual(instance, "instance-A") {
			t.Fatal("constructor argument read after call boundary", instance)
		}
		return &struct{}{}, nil
	}
	if err := LoadWAPBookReplyAdd(s, p); err != nil || !textEqual(s.INFO, "OK") {
		t.Fatal(err, s.INFO)
	}
}

func TestWAPBookReplyAddContractWaitingVisitOutsideCatch(t *testing.T) {
	s, p, probe := replyAddContractFixture(t)
	p.IPTime = func(int64) (bool, error) { return true, nil }
	failure, visits := errors.New("outside catch"), 0
	p.Visit = func(legacy.Text) error {
		visits++
		if visits == 2 {
			return failure
		}
		return nil
	}
	if err := LoadWAPBookReplyAdd(s, p); !errors.Is(err, failure) || visits != 2 {
		t.Fatal("independent WAITING Visit was omitted/caught", err, visits)
	}
	if !textEqual(s.INFO, "WAITING") || len(s.ERROR) != 0 || probe.session != nil || !reflect.DeepEqual(probe.order, []string{"showclass"}) {
		t.Fatal("WAITING performed writes or formatted outside failure", probe.order, s.INFO, s.ERROR)
	}
}

func TestWAPBookReplyAddContractProgrammingPanicNotCaught(t *testing.T) {
	s, p, probe := replyAddContractFixture(t)
	p.RequestValue = func(legacy.Text) (legacy.Text, error) { panic("programming bug") }
	defer func() {
		if got := recover(); got != "programming bug" || len(probe.order) != 0 || len(s.ERROR) != 0 {
			t.Fatal("programming panic disguised as C# error", got, probe.order, s.ERROR)
		}
	}()
	_ = LoadWAPBookReplyAdd(s, p)
}

func TestWAPBookReplyAddContractMissingErrorFormatter(t *testing.T) {
	s, p, probe := replyAddContractFixture(t)
	p.ExceptionString = nil
	p.Add = func(any, *WAPBBSReplyModel) (int64, error) { return 0, errors.New("original write failure") }
	if err := LoadWAPBookReplyAdd(s, p); !errors.Is(err, ErrWAPBookReplyPending) {
		t.Fatal("unported CLR formatter invented a Go ERROR", err)
	}
	if len(s.ERROR) != 0 || len(probe.order) != 0 || !textEqual(probe.session.(legacy.Text), "reply") {
		t.Fatal("missing formatter lost Session or executed later writes", s.ERROR, probe.order)
	}
}
