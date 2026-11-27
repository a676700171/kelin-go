package auth

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

// The frozen corpus already enters all three complete original BLL wrappers.
// Reuse it with the production BLL -> DAL API, not an invented second corpus.
func TestWAPUserVisitBLLAgainstCompleteOriginalIL(t *testing.T) {
	for _, c := range loadUserVisitDALOracle(t) {
		t.Run(c.Input.Name, func(t *testing.T) {
			runWAPUserVisitOriginalCase(t, c, true)
		})
	}
}

func TestWAPUserVisitBLLSavedReceiverRawArgumentsAndReturnWidth(t *testing.T) {
	type owner struct{ name string }
	a, b := &owner{"saved-A"}, &owner{"replacement-B"}
	site, user := legacy.Text(nil), legacy.Text{}
	ip, unit, sql := legacy.Text{0xd800, 0, 'x'}, legacy.TextFromString(" ss "), legacy.Text{0, 0xdfff}
	assertText := func(t *testing.T, got, want legacy.Text) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Fatal("BLL normalized UTF16/null argument", got, want)
		}
	}
	for _, method := range []string{"isLogin", "userActionTime", "UpdateSQL"} {
		t.Run(method, func(t *testing.T) {
			bll := &WAPUserVisitBLLReference{DAL: a}
			observations, calls := 0, 0
			p := WAPUserVisitBLLSteps{Observed: func(stage string, dal any) error {
				observations++
				if stage != "wrapper:dal" || dal != a {
					t.Fatal("saved field read changed")
				}
				bll.DAL = b
				return nil
			}}
			check := func(dal any) {
				calls++
				if dal != a || bll.DAL != b {
					t.Fatal("wrapper reread DAL after observation")
				}
			}
			p.IsLogin = func(dal any, s, u, address legacy.Text) (bool, error) {
				check(dal)
				assertText(t, s, site)
				assertText(t, u, user)
				assertText(t, address, ip)
				return true, nil
			}
			p.UserActionTime = func(dal any, s, u, address, timetype legacy.Text) (int64, error) {
				check(dal)
				assertText(t, s, site)
				assertText(t, u, user)
				assertText(t, address, ip)
				assertText(t, timetype, unit)
				return math.MinInt64, nil
			}
			p.UpdateSQL = func(dal any, raw legacy.Text) (int64, error) {
				check(dal)
				assertText(t, raw, sql)
				return math.MaxInt64, nil
			}
			switch method {
			case "isLogin":
				if value, err := IsLoginWAPUserBLL(bll, site, user, ip, p); !value || err != nil {
					t.Fatal(value, err)
				}
			case "userActionTime":
				if value, err := UserActionTimeWAPUserBLL(bll, site, user, ip, unit, p); value != math.MinInt64 || err != nil {
					t.Fatal(value, err)
				}
			case "UpdateSQL":
				if value, err := UpdateSQLWAPUserBLL(bll, sql, p); value != math.MaxInt64 || err != nil {
					t.Fatal(value, err)
				}
			}
			if observations != 1 || calls != 1 {
				t.Fatal("wrapper repeated a reached boundary", observations, calls)
			}
		})
	}
}

func TestWAPUserVisitBLLNullReceiverPendingAndPropagatedFailure(t *testing.T) {
	type owner struct{ marker int }
	var typedNull *owner
	for _, invoke := range []func(*WAPUserVisitBLLReference, WAPUserVisitBLLSteps) error{
		func(b *WAPUserVisitBLLReference, p WAPUserVisitBLLSteps) error {
			_, err := IsLoginWAPUserBLL(b, nil, nil, nil, p)
			return err
		},
		func(b *WAPUserVisitBLLReference, p WAPUserVisitBLLSteps) error {
			_, err := UserActionTimeWAPUserBLL(b, nil, nil, nil, nil, p)
			return err
		},
		func(b *WAPUserVisitBLLReference, p WAPUserVisitBLLSteps) error {
			_, err := UpdateSQLWAPUserBLL(b, nil, p)
			return err
		},
	} {
		for _, bll := range []*WAPUserVisitBLLReference{nil, {}, {DAL: typedNull}} {
			if err := invoke(bll, WAPUserVisitBLLSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal("CLR null changed to pending or success", err)
			}
		}
		bll := &WAPUserVisitBLLReference{DAL: &owner{1}}
		if err := invoke(bll, WAPUserVisitBLLSteps{}); !errors.Is(err, ErrWAPUserVisitBLLPending) {
			t.Fatal("reached missing leaf was not pending", err)
		}
		failure := errors.New("controlled DAL error")
		p := WAPUserVisitBLLSteps{
			IsLogin:        func(any, legacy.Text, legacy.Text, legacy.Text) (bool, error) { return false, failure },
			UserActionTime: func(any, legacy.Text, legacy.Text, legacy.Text, legacy.Text) (int64, error) { return 0, failure },
			UpdateSQL:      func(any, legacy.Text) (int64, error) { return 0, failure },
		}
		if err := invoke(bll, p); err != failure {
			t.Fatal("wrapper swallowed or replaced DAL error", err)
		}
		p.Observed = func(string, any) error { return failure }
		if err := invoke(bll, p); err != failure {
			t.Fatal("wrapper swallowed reached observer error", err)
		}
	}
}

func TestWAPUserVisitBLLUnknownUnitStillReachesSavedDAL(t *testing.T) {
	saved := &struct{ name string }{"DAL"}
	bll := &WAPUserVisitBLLReference{DAL: saved}
	for _, unit := range []legacy.Text{nil, {}, legacy.TextFromString("N"), legacy.TextFromString("SS"), legacy.TextFromString("ss\x00")} {
		calls := 0
		p := WAPUserVisitBLLSteps{UserActionTime: func(dal any, site, user, ip, timetype legacy.Text) (int64, error) {
			calls++
			if dal != saved || !reflect.DeepEqual(timetype, unit) {
				t.Fatal("saved DAL/raw unit changed")
			}
			return UserActionTimeWAPUserDAL(site, user, ip, timetype, WAPUserVisitDALSteps{})
		}}
		if value, err := UserActionTimeWAPUserBLL(bll, nil, nil, nil, unit, p); value != 0 || err != nil || calls != 1 {
			t.Fatal("BLL bypassed DAL for unknown unit", value, err, calls)
		}
	}
}
