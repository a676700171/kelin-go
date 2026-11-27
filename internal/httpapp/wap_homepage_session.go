package httpapp

import (
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Bind an already acquired InProc request session. Acquisition, cookie emission
// and request-wide locking belong to the HTTP lifecycle, not a SID callback.
func NewWAPHomepageSession(session *ASPNETSession) *auth.WAPLoadTailSession {
	if session == nil {
		return nil
	}
	key := func(name legacy.Text) (string, error) {
		if name == nil {
			return "", fmt.Errorf("%w: %w", auth.ErrWAPLoadInputPending, wapHomepageHTTPPending("null Session key"))
		}
		for _, unit := range name {
			if unit > 127 {
				return "", fmt.Errorf("%w: %w", auth.ErrWAPLoadInputPending, wapHomepageHTTPPending("non-ASCII Session key comparer"))
			}
		}
		return name.String(), nil
	}
	return &auth.WAPLoadTailSession{
		Get: func(name legacy.Text) (*auth.WAPLoadTailObject, error) {
			if session.store == nil {
				return nil, fmt.Errorf("%w: acquired Session store is unavailable", auth.ErrWAPLoadInputPending)
			}
			k, err := key(name)
			if err != nil {
				return nil, err
			}
			value, exists := session.GetText(k)
			if !exists || value == nil {
				return nil, nil
			}
			return &auth.WAPLoadTailObject{ToString: func() (legacy.Text, error) {
				return cloneSessionText(value), nil
			}}, nil
		},
		Set: func(name, value legacy.Text) error {
			k, err := key(name)
			if err != nil {
				return err
			}
			if !session.SetText(k, value) {
				return fmt.Errorf("%w: acquired Session entry is unavailable", auth.ErrWAPLoadInputPending)
			}
			return nil
		},
	}
}

// Binding itself reads neither cookie nor session item and cannot mint an
// identity. SID and Tail reacquire the same request session at their own edges.
func BindWAPHomepageSession(p auth.WAPHomepageSteps, session *ASPNETSession) auth.WAPHomepageSteps {
	store := NewWAPHomepageSession(session)
	get := func() (*auth.WAPLoadTailSession, error) { return store, nil }
	p.Input.SID.Session, p.Completion.Tail.Session = get, get
	return p
}
