package auth

import (
	"errors"
	"slices"
	"time"

	"kelin-go/internal/legacy"
)

var ErrNativeGamesChatDependency = errors.New("native games chat dependency unavailable")

type NativeGamesChatSpeech struct {
	SiteID, UserID, IsCheck             int64
	GameID, GameName, Nickname, Content string
	At                                  time.Time
}

type NativeGamesChatAddInput struct {
	SiteID, UserID                   int64
	GameID, Nickname, WaitingSeconds string
	Content, Previous                legacy.Text
	PreviousPresent                  bool
}

// Callbacks are the admitted request's real store/session/Visit. A committed
// insert is never retried or disguised as an uncommitted validation failure.
type NativeGamesChatAddSteps struct {
	IndexOf       func(legacy.Text, legacy.Text) (int, error)
	ActionSeconds func() (int64, error)
	SiteIsCheck   func() (int64, error)
	Now           func() time.Time
	Insert        func(NativeGamesChatSpeech) error
	Remember      func(legacy.Text) error
	Visit         func(legacy.Text) error
}

type NativeGamesChatAddOutcome struct {
	Info                      string
	Committed, VisitAttempted bool
}
type NativeGamesChatAddFailure struct {
	Stage   string
	Outcome NativeGamesChatAddOutcome
	Cause   error
}

func (e *NativeGamesChatAddFailure) Error() string {
	return "native games chat stopped after " + e.Stage
}
func (e *NativeGamesChatAddFailure) Unwrap() error { return e.Cause }

// Latest GamesClassManager.Tool.GetGameCN lowercases but does not Trim.
// These labels do not establish route availability for another game.
func NativeGamesChatGameName(id string) (string, error) {
	value, err := legacy.CLRLowerZhCN(legacy.TextFromString(id))
	if err != nil {
		return "", err
	}
	switch value.String() {
	case "stone":
		return "\u77f3\u5934", nil
	case "chuiniu":
		return "\u5439\u725b", nil
	case "touzi":
		return "\u9ab0\u5b50", nil
	case "apple":
		return "\u82f9\u679c\u673a", nil
	case "quankun":
		return "\u4e7e\u5764\u5b9d", nil
	case "horse":
		return "\u8d5b\u9a6c\u573a", nil
	case "shoot":
		return "\u5c04\u95e8", nil
	case "war":
		return "\u519b\u56e2", nil
	case "lucky28":
		return "\u5e78\u8fd028", nil
	case "egg":
		return "\u7838\u91d1\u86cb", nil
	case "marksix":
		return "\u535a\u5f69", nil
	case "happyten":
		return "\u5feb\u4e50\u5341\u5206", nil
	case "wabao":
		return "\u6316\u5b9d", nil
	case "ball":
		return "\u7403\u5f69", nil
	default:
		return "\u5f53\u524d", nil
	}
}

func AddNativeGamesChatOriginal(in NativeGamesChatAddInput, p NativeGamesChatAddSteps) (out NativeGamesChatAddOutcome, err error) {
	fail := func(stage string, cause error) (NativeGamesChatAddOutcome, error) {
		return out, &NativeGamesChatAddFailure{Stage: stage, Outcome: out, Cause: cause}
	}
	if in.SiteID <= 0 || in.UserID <= 0 || in.Content == nil {
		return fail("admission", ErrNativeGamesChatDependency)
	}
	if len(in.Content.Trim()) == 0 {
		out.Info = "NULL"
	} else {
		if p.IndexOf == nil {
			return fail("content IndexOf", ErrNativeGamesChatDependency)
		}
		position, e := p.IndexOf(in.Content, legacy.TextFromString("$("))
		if e != nil {
			return fail("content IndexOf", e)
		}
		if position >= 0 {
			out.Info = "ERR_FORMAT"
		} else if in.PreviousPresent && slices.Equal(in.Content, in.Previous) {
			out.Info = "REPEAT"
		} else {
			waiting, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(in.WaitingSeconds))
			if e != nil {
				return fail("waiting parse", e)
			}
			if waiting != 0 {
				if p.ActionSeconds == nil {
					return fail("userActionTime", ErrNativeGamesChatDependency)
				}
				elapsed, e := p.ActionSeconds()
				if e != nil {
					return fail("userActionTime", e)
				}
				if waiting > elapsed {
					out.Info = "WAITING"
				}
			}
			if out.Info == "" {
				if p.SiteIsCheck == nil {
					return fail("site isCheck", ErrNativeGamesChatDependency)
				}
				isCheck, e := p.SiteIsCheck()
				if e != nil {
					return fail("site isCheck", e)
				}
				name, e := NativeGamesChatGameName(in.GameID)
				if e != nil {
					return fail("GetGameCN", e)
				}
				if p.Now == nil {
					return fail("DateTime.Now", ErrNativeGamesChatDependency)
				}
				at := p.Now()
				if at.IsZero() {
					return fail("DateTime.Now", ErrNativeGamesChatDependency)
				}
				speech := NativeGamesChatSpeech{SiteID: in.SiteID, UserID: in.UserID, IsCheck: isCheck, GameID: in.GameID, GameName: name, Nickname: in.Nickname, Content: in.Content.String(), At: at}
				if p.Insert == nil {
					return fail("Add", ErrNativeGamesChatDependency)
				}
				if e = p.Insert(speech); e != nil {
					var committed *NativeWaBaoCommandFailure
					if errors.As(e, &committed) && committed != nil && committed.CommandCommitted {
						out.Committed = true
					}
					return fail("Add", e)
				}
				out.Info, out.Committed = "OK", true
				if p.Remember == nil {
					return fail("Session content", ErrNativeGamesChatDependency)
				}
				if e = p.Remember(slices.Clone(in.Content)); e != nil {
					return fail("Session content", e)
				}
			}
		}
	}
	text := slices.Clone(in.Content)
	if len(text) > 10 {
		text = append(text[:10], legacy.TextFromString("...")...)
	}
	if p.Visit == nil {
		return fail("VisiteCount", ErrNativeGamesChatDependency)
	}
	out.VisitAttempted = true
	if e := p.Visit(text); e != nil {
		return fail("VisiteCount", e)
	}
	return out, nil
}
