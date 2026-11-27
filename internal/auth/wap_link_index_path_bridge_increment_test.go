package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPLinkIndexPathBridgeIncrement(t *testing.T) {
	x := legacy.TextFromString
	for _, reference := range []bool{true, false} {
		name, prefix, wanted := "reference-no-sid", "http", "/link/index.aspx?siteid=+001000&classid=-002"
		if !reference {
			name, prefix, wanted = "legacy-raw-sid", "http://", wanted+"&sid=A&action=webAdmin"
		}
		t.Run(name, func(t *testing.T) {
			var events []string
			stop := errors.New("transfer termination")
			p := WAPIndexPathSteps{
				Trim: func(v legacy.Text) (legacy.Text, error) { events = append(events, "trim"); return v.Trim(), nil },
				Lower: func(v legacy.Text) (legacy.Text, error) {
					events = append(events, "lower")
					return legacy.CLRLowerZhCN(v)
				},
				StartsWith: func(v, start legacy.Text) (bool, error) {
					events = append(events, "starts:"+start.String())
					return strings.HasPrefix(v.String(), start.String()), nil
				},
				EndsWith: func(v, end legacy.Text) (bool, error) {
					events = append(events, "ends:"+end.String())
					return strings.HasSuffix(v.String(), end.String()), nil
				},
				Server: func() (*WAPIndexTransfer, error) {
					events = append(events, "server")
					return &WAPIndexTransfer{Transfer: func(target legacy.Text) error {
						events = append(events, "transfer")
						if target.String() != wanted {
							t.Fatal("source-profile transfer text differs", target)
						}
						return stop
					}}, nil
				},
				Response: func() (*WAPIndexRedirect, error) { t.Fatal("ASPX used Redirect"); return nil, nil },
			}
			err := NavigateWAPLinkIndexPath(WAPIndexPathState{Path: x(" \tLiNk/InDeX.AsPx\r\n"), SiteID: x("+001000"), ClassID: x("-002"), SID: x("A&action=webAdmin")}, p, reference)
			if err != stop || !reflect.DeepEqual(events, []string{"trim", "lower", "starts:" + prefix, "ends:.aspx", "server", "transfer"}) {
				t.Fatal("original navigation order differs", events, err)
			}
		})
	}
	t.Run("failure-prefix", func(t *testing.T) {
		for at := 1; at <= 6; at++ {
			calls := 0
			stop := errors.New("reached dependency")
			step := func() error {
				calls++
				if calls == at {
					return stop
				}
				return nil
			}
			p := WAPIndexPathSteps{
				Trim:       func(v legacy.Text) (legacy.Text, error) { return v, step() },
				Lower:      func(v legacy.Text) (legacy.Text, error) { return v, step() },
				StartsWith: func(legacy.Text, legacy.Text) (bool, error) { return false, step() },
				EndsWith:   func(legacy.Text, legacy.Text) (bool, error) { return true, step() },
				Server: func() (*WAPIndexTransfer, error) {
					return &WAPIndexTransfer{Transfer: func(legacy.Text) error { return step() }}, step()
				},
			}
			if err := NavigateWAPLinkIndexPath(WAPIndexPathState{Path: x("link/index.aspx")}, p, true); err != stop || calls != at {
				t.Fatal("failure ran beyond original prefix", at, calls, err)
			}
		}
	})
	t.Run("unqualified-paths", func(t *testing.T) {
		p := WAPIndexPathSteps{Trim: func(v legacy.Text) (legacy.Text, error) { return v.Trim(), nil }, Lower: legacy.CLRLowerZhCN,
			StartsWith: func(v, q legacy.Text) (bool, error) { return strings.HasPrefix(v.String(), q.String()), nil },
			EndsWith:   func(v, q legacy.Text) (bool, error) { return strings.HasSuffix(v.String(), q.String()), nil },
			Server:     func() (*WAPIndexTransfer, error) { t.Fatal("unqualified module acquired Server"); return nil, nil },
		}
		for _, path := range []string{"http://host/link/index.aspx", "https://host/link/index.aspx", "bbs/index.aspx", "link/index.asp", "link/index.aspx?extra=1", "/link/index.aspx"} {
			if err := NavigateWAPLinkIndexPath(WAPIndexPathState{Path: x(path)}, p, true); !errors.Is(err, ErrWAPIndexPending) {
				t.Fatal("finite adapter widened", path, err)
			}
		}
		if err := NavigateWAPLinkIndexPath(WAPIndexPathState{}, p, true); err != legacy.ErrCLRNullString {
			t.Fatal("nil path changed", err)
		}
	})
}
