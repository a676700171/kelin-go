package httpapp

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func replyNextPasswordOnly(t *testing.T, p *nativeReplyPage, password string) {
	t.Helper()
	form := url.Values{}
	for _, part := range p.values.Form {
		if part.Name != nil && !nativeReplyPasswordDataKey(part.Name.String()) && !strings.EqualFold(part.Name.String(), "needpassword") {
			form.Add(part.Name.String(), part.Value.String())
		}
	}
	form.Set("needpassword", password)
	parsed, err := legacy.ParseRequestValues("", []byte(form.Encode()), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	p.values = parsed
	p.passwordState = ""
}
func TestReplyNextPasswordSuspendsOriginalRawFieldsOnlyInSession(t *testing.T) {
	_, p, _, _ := replyNextFixture(t)
	replyNextFormSet(t, &p, "content", "<raw> & text")
	replyNextFormSet(t, &p, "secret", "private secret")
	if err := nativeReplyPasswordSave(p, frontend.BookRepliesPasswordRequired, "password required"); err != nil {
		t.Fatal(err)
	}
	replyNextPasswordOnly(t, &p, "pw")
	if err := nativeReplyPasswordRestore(&p); err != nil {
		t.Fatal(err)
	}
	if content, _ := nativeReplySingle(p.values.Form, "content"); content.String() != "<raw> & text" {
		t.Fatal(content)
	}
	if secret, _ := nativeReplySingle(p.values.Form, "secret"); secret.String() != "private secret" {
		t.Fatal(secret)
	}
	input, err := nativeReplyPasswordLoad(p)
	if err != nil || input == nil || input.State != frontend.BookRepliesPasswordRequired {
		t.Fatal(input, err)
	}
	if err := nativeReplyPasswordClear(p); err != nil {
		t.Fatal(err)
	}
	input, err = nativeReplyPasswordLoad(p)
	if err != nil || input != nil {
		t.Fatal(input, err)
	}
}
func TestReplyNextPasswordRestoreRejectsOverridesAndChangedDirectedActor(t *testing.T) {
	_, p, _, _ := replyNextFixture(t)
	p.floor, p.replyID, p.toUser = 2, 3, 4
	if _, err := nativeReplyToken(p, true); err != nil {
		t.Fatal(err)
	}
	if err := nativeReplyPasswordSave(p, frontend.BookRepliesPasswordRejected, "wrong password"); err != nil {
		t.Fatal(err)
	}
	replyNextPasswordOnly(t, &p, "pw")
	replyNextFormSet(t, &p, "content", "override")
	if err := nativeReplyPasswordRestore(&p); err == nil {
		t.Fatal("accepted override")
	}
	replyNextPasswordOnly(t, &p, "pw")
	p.toUser = 5
	if err := nativeReplyPasswordRestore(&p); err == nil {
		t.Fatal("accepted different recipient")
	}
}
func TestReplyNextWriterPasswordRequiredRejectedAndResumeEffects(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	s.PasswordGate = auth.NativeMemberPasswordGate{Now: s.Now, CheckCode: legacy.Text{}, PasswordPromptDisabled: legacy.TextFromString("0")}
	p.policy.NeedPassword = true
	result, err := s.write(context.Background(), r, &p)
	if err != nil || result.PasswordState != frontend.BookRepliesPasswordRequired || result.TailReached || len(f.log) != 0 || p.progress.SessionContentWritten {
		t.Fatal(result, f.log, err)
	}
	replyNextPasswordOnly(t, &p, "wrong")
	result, err = s.write(context.Background(), r, &p)
	if err != nil || result.PasswordState != frontend.BookRepliesPasswordRejected || len(f.log) != 0 {
		t.Fatal(result, f.log, err)
	}
	replyNextPasswordOnly(t, &p, "pw")
	result, err = s.write(context.Background(), r, &p)
	if err != nil || result.Code != "OK" || f.model == nil || f.model.Content.String() != "fresh reply" || len(p.cookies) != 1 {
		t.Fatal(result, f.model, p.cookies, err)
	}
}
func TestReplyNextAnonymousTokenNeedsRealAnonymousIdentity(t *testing.T) {
	_, p, _, _ := replyNextFixture(t)
	p.page.user = nil
	p.page.context.SID = ""
	p.page.envelope.Identity = auth.NativeMemberIdentityResult{Outcome: auth.NativeMemberIdentityAnonymous}
	csrf, err := nativeReplyToken(p, true)
	if err != nil {
		t.Fatal(err)
	}
	replyNextFormSet(t, &p, "sid", "")
	replyNextFormSet(t, &p, "csrf", csrf)
	if err := nativeReplyCheckToken(p); err != nil {
		t.Fatal(err)
	}
	p.page.envelope.Identity.Outcome = auth.NativeMemberIdentityInvalid
	if err := nativeReplyCheckToken(p); err == nil {
		t.Fatal("downgraded invalid member to guest")
	}
}
func TestReplyNextPasswordKeepsTwoDirectedSuspensionsIndependent(t *testing.T) {
	_, first, _, _ := replyNextFixture(t)
	first.floor, first.replyID, first.toUser = 2, 3, 4
	first.replyText, first.replyIDText, first.toUserText = "2", "3", "4"
	firstToken, err := nativeReplyToken(first, true)
	if err != nil {
		t.Fatal(err)
	}
	replyNextFormSet(t, &first, "csrf", firstToken)
	replyNextFormSet(t, &first, "content", "first target")
	if err := nativeReplyPasswordSave(first, frontend.BookRepliesPasswordRequired, "first prompt"); err != nil {
		t.Fatal(err)
	}
	second := first
	second.floor, second.replyID, second.toUser = 5, 6, 7
	second.replyText, second.replyIDText, second.toUserText = "5", "6", "7"
	secondToken, err := nativeReplyToken(second, true)
	if err != nil || secondToken == firstToken {
		t.Fatal("shared directed operation token", err)
	}
	replyNextFormSet(t, &second, "csrf", secondToken)
	replyNextFormSet(t, &second, "content", "second target")
	if err := nativeReplyPasswordSave(second, frontend.BookRepliesPasswordRequired, "second prompt"); err != nil {
		t.Fatal(err)
	}
	replyNextPasswordOnly(t, &first, "pw")
	if err := nativeReplyPasswordRestore(&first); err != nil {
		t.Fatal(err)
	}
	if value, _ := nativeReplySingle(first.values.Form, "content"); value.String() != "first target" {
		t.Fatal(value)
	}
	if err := nativeReplyPasswordClear(first); err != nil {
		t.Fatal(err)
	}
	replyNextPasswordOnly(t, &second, "pw")
	if err := nativeReplyPasswordRestore(&second); err != nil {
		t.Fatal(err)
	}
	if value, _ := nativeReplySingle(second.values.Form, "content"); value.String() != "second target" {
		t.Fatal(value)
	}
}
