package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

type WAPLinkModifyLatestSteps struct {
	WAPLinkModifySteps
	URLtoWAP func(legacy.Text) (legacy.Text, error)
}

// LoadWAPLinkModifyLatest runs the inherited page lifecycle before the latest
// business page. Keep it separate from LoadWAPLinkModify, which is legacy-only.
func LoadWAPLinkModifyLatest(s *WAPLinkModifyState, base WAPHomepageSteps, p WAPLinkModifyLatestSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPLinkModifyLatestPage(s, p)
}

// LoadWAPLinkModifyLatestPage uses the latest record and five-field editor.
// The native admission barrier stops a failed read/admission before writing,
// unlike the retained original catch continuation. It does not roll back Update.
func LoadWAPLinkModifyLatestPage(s *WAPLinkModifyState, p WAPLinkModifyLatestSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	s.Action = wapLinkModifyRequest(p.WAPLinkModifySteps, "action")
	s.ID = wapLinkModifyRequest(p.WAPLinkModifySteps, "id")
	s.Page = wapLinkModifyRequest(p.WAPLinkModifySteps, "page")
	s.BLL = nil
	catch := func(inner error) error {
		if inner == nil || errors.Is(inner, ErrWAPLinkPending) || wapBookListUnfinished(inner, p.IsPending) ||
			(p.IsTerminal != nil && p.IsTerminal(inner)) {
			return inner
		}
		wapLinkNeed(p.ExceptionString != nil, "latest admin_WAPmodify Exception.ToString")
		s.ERROR = wapBookActionMust(p.ExceptionString(inner))
		return nil
	}
	read := p.WAPLinkModifySteps
	// An adapter must terminate a missing/foreign record. Do not interpret a
	// returning Response.End/ShowTip callback as permission to continue.
	read.End = func() error {
		wapLinkNeed(p.End != nil, "latest admin_WAPmodify Response.End")
		if err := p.End(); err != nil {
			return err
		}
		return ErrWAPLinkPending
	}
	read.ShowTip = func(message, back legacy.Text) error {
		wapLinkNeed(p.ShowTip != nil, "latest admin_WAPmodify ShowTipInfo")
		if err := p.ShowTip(message, back); err != nil {
			return err
		}
		return ErrWAPLinkPending
	}
	var owner any
	if readErr := loadWAPLinkModifyRead(s, read, &owner); readErr != nil {
		return catch(readErr)
	}
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	return catch(loadWAPLinkModifyLatestWrite(s, p, owner))
}

func loadWAPLinkModifyLatestWrite(s *WAPLinkModifyState, p WAPLinkModifyLatestSteps, owner any) (err error) {
	defer wapBookActionRecover(&err)
	if s.Book == nil || wapNullModelReference(owner) {
		return legacy.ErrCLRNullString
	}
	if s.Book.ID != wapLinkModifyParse(p.WAPLinkModifySteps, s.ID) || s.Book.Image == nil || s.Book.File == nil || s.Book.RedirectURL == nil {
		return ErrWAPLinkPending
	}
	// Stage a full, detached latest model so invalid forms cannot mutate the
	// loaded record or erase image/file columns omitted by the ordinary form.
	model := cloneWAPLinkModifyLatestModel(s.Book)
	for _, key := range []string{"book_title", "book_author", "book_pub", "book_content", "redirectURL"} {
		value := wapLinkModifyRequest(p.WAPLinkModifySteps, key)
		switch key {
		case "book_title":
			model.Title = cloneWAPLinkModifyLatestText(value)
		case "book_author":
			model.Author = cloneWAPLinkModifyLatestText(value)
		case "book_pub":
			model.Pub = cloneWAPLinkModifyLatestText(value)
		case "book_content":
			model.Content = cloneWAPLinkModifyLatestText(value)
		case "redirectURL":
			wapLinkNeed(p.URLtoWAP != nil, "latest admin_WAPmodify URLtoWAP")
			model.RedirectURL = wapBookActionMust(p.URLtoWAP(value))
		}
	}
	model.MakerID = wapLinkModifyParse(p.WAPLinkModifySteps, s.UserID)
	trim := func(value legacy.Text) legacy.Text {
		if value == nil {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
		wapLinkNeed(p.Trim != nil, "latest admin_WAPmodify text.Trim")
		return wapBookActionMust(p.Trim(value))
	}
	if textEqual(trim(model.Title), "") || textEqual(trim(model.Content), "") {
		s.INFO = legacy.TextFromString("NULL")
		return nil
	}
	model.RedirectURL = cloneWAPLinkModifyLatestText(model.RedirectURL)
	// A separate guarded owner must validate metadata, rows and durability;
	// affected-row zero retains the original Update(void) success behavior.
	wp := p.WAPLinkModifySteps
	wapLinkNeed(wp.Update != nil, "latest admin_WAPmodify link.Update")
	wapBookActionMust(wp.Update(owner, model))
	s.Book = model
	s.INFO = legacy.TextFromString("OK")
	return nil
}

func cloneWAPLinkModifyLatestModel(source *WAPLinkModel) *WAPLinkModel {
	model := *source
	model.Title, model.Author, model.Pub = cloneWAPLinkModifyLatestText(source.Title), cloneWAPLinkModifyLatestText(source.Author), cloneWAPLinkModifyLatestText(source.Pub)
	model.Content, model.ClassName = cloneWAPLinkModifyLatestText(source.Content), cloneWAPLinkModifyLatestText(source.ClassName)
	model.Image, model.File, model.RedirectURL = cloneWAPLinkModifyLatestText(source.Image), cloneWAPLinkModifyLatestText(source.File), cloneWAPLinkModifyLatestText(source.RedirectURL)
	return &model
}

func cloneWAPLinkModifyLatestText(value legacy.Text) legacy.Text {
	if value == nil {
		return nil
	}
	return append(legacy.Text{}, value...)
}
