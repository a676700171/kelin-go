package frontend

import (
	"encoding/hex"
	"errors"
	"strings"
)

func memberAlbumPasswordOutcome(outcome MemberAlbumOutcome) bool {
	return outcome == MemberAlbumPasswordRequired || outcome == MemberAlbumPasswordRejected
}
func memberAlbumPasswordKind(kind MemberAlbumKind) bool {
	switch kind {
	case MemberAlbumEdit, MemberAlbumMove, MemberAlbumDelete, MemberAlbumCategories, MemberAlbumCategoryEdit, MemberAlbumCategoryDelete:
		return true
	}
	return false
}

// The real backend holds the original method, query and suspended values in
// its session. This form only returns its already issued continuation ticket.
func memberAlbumPasswordPromptPrepare(view MemberAlbumView) (*MemberPasswordPrompt, error) {
	prompt := cloneMemberPasswordPrompt(view.PasswordPrompt)
	target, err := MemberAlbumPath(view.Kind)
	if err != nil {
		return nil, err
	}
	if !memberAlbumPasswordKind(view.Kind) || view.Navigation == nil || view.Navigation.State != NativeAccountMember {
		return nil, errors.New("album password gate is not an original authenticated owner entry")
	}
	if err := validateMemberPasswordPrompt(prompt, view.PageContext, target); err != nil {
		return nil, err
	}
	if err := memberAlbumText(prompt.ClientIP); err != nil {
		return nil, err
	}
	if view.SmallTypeID != "" && !memberAlbumNumber(view.SmallTypeID, true) {
		return nil, errors.New("album password category context is invalid")
	}
	needsRecord := view.Kind == MemberAlbumEdit || view.Kind == MemberAlbumMove || view.Kind == MemberAlbumCategoryEdit
	if needsRecord && !memberAlbumNumber(view.RecordID, false) {
		return nil, errors.New("album password gate lacks original record context")
	}
	if !needsRecord && view.RecordID != "" && !memberAlbumNumber(view.RecordID, true) {
		return nil, errors.New("album password gate record context is invalid")
	}
	names := []string{"siteid", "classid", "sid", "csrf", "action", "continuation"}
	if len(prompt.HiddenFields) != len(names) {
		return nil, errors.New("album password continuation context is incomplete or widened")
	}
	expected := map[string]string{"siteid": view.SiteID, "classid": view.ClassID, "sid": view.SID, "action": "resume"}
	for i, field := range prompt.HiddenFields {
		if field.Name != names[i] || memberAlbumText(field.Name, field.Value) != nil {
			return nil, errors.New("album password continuation hidden order or context differs from its issuer")
		}
		switch field.Name {
		case "csrf":
			if strings.TrimSpace(field.Value) == "" || field.Value == view.SID {
				return nil, errors.New("album password gate lacks independent real CSRF")
			}
		case "continuation":
			if len(field.Value) != 64 || strings.ToLower(field.Value) != field.Value {
				return nil, errors.New("album password continuation differs from the issued token shape")
			}
			decoded, err := hex.DecodeString(field.Value)
			if err != nil || len(decoded) != 32 {
				return nil, errors.New("album password continuation differs from the issued token shape")
			}
		default:
			if expected[field.Name] != field.Value {
				return nil, errors.New("album password continuation changes actual session context or resume action")
			}
		}
	}
	return prompt, nil
}
