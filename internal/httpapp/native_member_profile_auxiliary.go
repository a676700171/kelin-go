package httpapp

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

var nativeMemberProfileCardInputNames = strings.Split("ltd,realname,zhiye,mobile,tel,email,website,address,post,sale,nameid,bank,cardnum,ishidden", ",")
var nativeMemberProfileFriendsInputNames = strings.Split("purpost,name,sex,age,cm,kg,city,y,m,d,nation,star,blood,education,profession,monthpay,religion,love,nature,looks,marriage,qq,email,speciality,condition,aphorism,loveclothes,lovestar,loveanimal,lovefood,lovecolor,lovemusic,other", ",")

func nativeMemberProfileAuxiliaryForm(snapshot repository.NativeMemberProfileAuxiliarySnapshot, kind, path, token string, page frontend.PageContext) (*frontend.MemberProfileEditorForm, error) {
	form := &frontend.MemberProfileEditorForm{ActionURL: path, HiddenFields: nativeMemberProfileHidden(page, token, "gomod")}
	names := nativeMemberProfileCardInputNames
	if kind == "friends" {
		names = nativeMemberProfileFriendsInputNames
	}
	values := map[string]string{}
	for _, name := range names {
		if kind == "friends" && (name == "y" || name == "m" || name == "d") {
			continue
		}
		cell, err := snapshot.Value(name)
		if err != nil {
			return nil, err
		}
		values[name] = cell.String
	}
	if kind == "card" {
		form.Card = &frontend.MemberProfileCardValues{Company: values["ltd"], RealName: values["realname"], Occupation: values["zhiye"], Mobile: values["mobile"], Telephone: values["tel"], Email: values["email"], Website: values["website"], Address: values["address"], PostalCode: values["post"], BusinessScope: values["sale"], IdentityNumber: values["nameid"], Bank: values["bank"], CardNumber: values["cardnum"], Hidden: values["ishidden"]}
	} else if kind == "friends" {
		birthday, err := snapshot.Value("birthday")
		if err != nil {
			return nil, err
		}
		parts := strings.Split(birthday.String+"---", "-")
		form.Friends = &frontend.MemberProfileFriendsValues{Purpose: values["purpost"], Name: values["name"], Sex: values["sex"], Age: values["age"], Height: values["cm"], Weight: values["kg"], City: values["city"], Year: parts[0], Month: parts[1], Day: parts[2], Nation: values["nation"], Star: values["star"], Blood: values["blood"], Education: values["education"], Profession: values["profession"], MonthlyPay: values["monthpay"], Religion: values["religion"], Hobbies: values["love"], Nature: values["nature"], Looks: values["looks"], Marriage: values["marriage"], QQ: values["qq"], Email: values["email"], Speciality: values["speciality"], Conditions: values["condition"], Aphorism: values["aphorism"], Clothes: values["loveclothes"], Celebrity: values["lovestar"], Animal: values["loveanimal"], Food: values["lovefood"], Color: values["lovecolor"], Music: values["lovemusic"], Other: values["other"]}
	} else {
		return nil, ErrNativeMemberProfilePage
	}
	return form, nil
}

func (s NativeMemberProfileService) loadAuxiliary(ctx context.Context, values legacy.RequestValues, r *http.Request, session *ASPNETSession, page nativeMemberResolvedPage, path, token string, owner repository.NativeMemberProfileSnapshot, identity *frontend.MemberProfileIdentity, out nativeMemberProfileResult, progress *NativeMemberProfileOperationError) (nativeMemberProfileResult, error) {
	kind := string(out.editor.Kind)
	progress.Stage = "same-binding full auxiliary read"
	before, err := s.Auxiliary.ReadNativeMemberProfileAuxiliary(ctx, owner, kind)
	if err != nil {
		return out, err
	}
	form, err := nativeMemberProfileAuxiliaryForm(before, kind, path, token, page.context)
	if err != nil {
		return out, err
	}
	out.editor.Form, out.editor.Identity, out.editor.Outcome = form, identity, frontend.MemberEditorForm
	if r.Method != http.MethodPost || values.Form.Get("action") == nil {
		return out, nil
	}
	if values.Form.Get("action").String() != "gomod" {
		return out, ErrNativeMemberProfilePage
	}
	names := nativeMemberProfileCardInputNames
	if kind == "friends" {
		names = nativeMemberProfileFriendsInputNames
	}
	inputs := map[string]legacy.Text{}
	for _, name := range names {
		if values.Form.Get(name) == nil {
			out.editor.Outcome, out.editor.Feedback.ErrorText = frontend.MemberEditorInvalid, "Profile input is incomplete."
			return out, nil
		}
		value, err := legacy.NativeMemberRequestValue(values, name, page.filter)
		if err != nil {
			return out, err
		}
		inputs[name] = value
	}
	progress.Stage = "original auxiliary parameter plan"
	var mutation repository.NativeMemberProfileAuxiliaryMutation
	if kind == "card" {
		mutation, err = repository.PlanNativeMemberProfileCard(before, inputs, s.Now())
	} else {
		mutation, err = repository.PlanNativeMemberProfileFriends(before, inputs)
	}
	if err != nil {
		if !errors.Is(err, repository.ErrNativeMemberProfileInput) {
			return out, err
		}
		out.editor.Outcome, out.editor.Feedback.ErrorText = frontend.MemberEditorInvalid, "Profile input is invalid."
		return out, nil
	}
	if !session.SetString("NativeMemberProfile:"+path+":Token", "") {
		return out, ErrNativeMemberProfilePage
	}
	progress.Stage = "qualified auxiliary CAS full readback"
	receipt, err := s.Auxiliary.WriteNativeMemberProfileAuxiliary(ctx, before, mutation)
	progress.Receipt = &receipt
	if err != nil {
		return out, err
	}
	if !receipt.Attempted || !receipt.Committed || !receipt.ReadBackVerified || receipt.UserID != page.user.UserID || receipt.SiteID != page.user.SiteID || receipt.Kind != kind || receipt.Affected != 1 {
		return out, repository.ErrNativeMemberProfileUnconfirmed
	}
	progress.Stage = "fresh auxiliary form read"
	freshOwner, err := s.Store.ReadNativeMemberProfile(ctx, page.envelope.Identity.Member)
	if err != nil {
		return out, err
	}
	after, err := s.Auxiliary.ReadNativeMemberProfileAuxiliary(ctx, freshOwner, kind)
	if err != nil {
		return out, err
	}
	if !after.Exists() {
		return out, repository.ErrNativeMemberProfileUnconfirmed
	}
	newToken, err := nativeMemberProfileCSRF(session, page, path)
	if err != nil {
		return out, err
	}
	form, err = nativeMemberProfileAuxiliaryForm(after, kind, path, newToken, page.context)
	if err != nil {
		return out, err
	}
	out.editor.Form, out.editor.Feedback, out.editor.Outcome = form, frontend.MemberProfileEditorFeedback{}, frontend.MemberEditorUpdated
	if !before.Exists() {
		out.editor.Outcome = frontend.MemberEditorAdded
	}
	out.editor.Receipt = &frontend.MemberProfileEditorReceipt{Kind: out.editor.Kind, UserID: identity.UserID, Committed: true, ReadBackVerified: true}
	return out, nil
}
