package httpapp

import (
	"crypto/rand"
	"encoding/hex"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func wapReferenceActionTokenSteps(session *ASPNETSession) auth.WAPReferenceActionTokenSteps {
	keyString := func(key legacy.Text) (string, error) {
		for _, unit := range key {
			if unit > 127 {
				return "", auth.ErrWAPBookViewPending
			}
		}
		return key.String(), nil
	}
	return auth.WAPReferenceActionTokenSteps{
		Get: func(key legacy.Text) (any, error) {
			if session == nil || session.store == nil {
				return nil, auth.ErrWAPBookViewPending
			}
			name, err := keyString(key)
			if err != nil {
				return nil, err
			}
			value, found := session.GetText(name)
			if !found || value == nil {
				return nil, nil
			}
			return value, nil
		},
		Set: func(key legacy.Text, value any) error {
			name, err := keyString(key)
			if err != nil {
				return err
			}
			text, ok := value.(legacy.Text)
			if !ok {
				return auth.ErrWAPBookViewPending
			}
			if !session.SetText(name, text) {
				return auth.ErrWAPBookViewPending
			}
			return nil
		},
		ToString: func(value any) (legacy.Text, error) {
			text, ok := value.(legacy.Text)
			if !ok {
				return nil, auth.ErrWAPBookViewPending
			}
			if text == nil {
				return nil, legacy.ErrCLRNullString
			}
			return text, nil
		},
		NewToken: func() (legacy.Text, error) {
			var value [16]byte
			if _, err := rand.Read(value[:]); err != nil {
				return nil, err
			}
			value[6] = (value[6] & 15) | 64
			value[8] = (value[8] & 63) | 128
			return legacy.TextFromString(hex.EncodeToString(value[:])), nil
		},
	}
}

func referenceBookReplyActionToken(s *auth.WAPBookViewState, session *ASPNETSession) (legacy.Text, error) {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return nil, legacy.ErrCLRNullString
	}
	object := append(append(append(append(append(legacy.Text{}, s.ID...), ':'), s.SiteID...), ':'), s.ClassID...)
	return auth.GetWAPReferenceActionToken(legacy.TextFromString("bbs_reply_add"), object, wapReferenceActionTokenSteps(session))
}

func wapReferenceActionTokenRequest(h *WAPHomepageHTTP) auth.WAPReferenceActionTokenRequestSteps {
	read := func(form bool, name legacy.Text) (legacy.Text, error) {
		values, err := h.Values()
		if err != nil {
			return nil, err
		}
		collection := values.Query
		if form {
			collection = values.Form
		}
		for _, parameter := range collection {
			for _, unit := range parameter.Name {
				if unit > 127 {
					return nil, wapHomepageHTTPPending("reference token non-ASCII request key comparison")
				}
			}
		}
		return collection.Get(name.String()), nil
	}
	return auth.WAPReferenceActionTokenRequestSteps{Form: func(name legacy.Text) (legacy.Text, error) { return read(true, name) }, Query: func(name legacy.Text) (legacy.Text, error) { return read(false, name) }}
}
