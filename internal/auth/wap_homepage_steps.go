package auth

// Only dependency slots are grouped here. The full live page/model/list/builder
// state stays in WAPLoadBodyState throughout base Load and derived Page_Load.
type WAPHomepageSteps struct {
	Bootstrap  WAPBootstrapSteps
	Input      WAPLoadInputSteps
	Defaults   WAPLoadDefaultsSteps
	Body       WAPLoadBodySteps
	Class      WAPLoadClassSteps
	Completion WAPLoadCompletionSteps
	Page       WAPLiveIndexSteps
}

func (p WAPHomepageSteps) Load(s *WAPLoadBodyState) error {
	return LoadWAPHomepage(s, p.Bootstrap, p.Input, p.Defaults, p.Body, p.Class, p.Completion, p.Page)
}

// Bind current complete model access without replacing the DAL/cache/language
// callbacks or allocating a replacement member/site during page loading.
func (p WAPHomepageSteps) WithUserModelAccessors() WAPHomepageSteps {
	u := WAPUserModelAccessors()
	bind := func(p WAPBodyUserSteps) WAPBodyUserSteps {
		p.UserText, p.UserNumber, p.SetText, p.SetNumber = u.UserText, u.UserNumber, u.SetText, u.SetNumber
		return p
	}
	p.Defaults.Model, p.Body.User = bind(p.Defaults.Model), bind(p.Body.User)
	return p
}

// Bind one runtime profile at every direct culture edge, without invoking any
// callback or prechecking dependencies of branches that have not been reached.
// Empty culture slots deliberately remove stale fixture/ordinal fallbacks.
func (p WAPHomepageSteps) WithCulture(c WAPCultureSteps) WAPHomepageSteps {
	p.Input.Source.IndexOf = c.IndexOf
	p.Body.StartsWith = c.StartsWith
	p.Class.IndexOf = c.IndexOf
	p.Completion.Tail.IndexOf = c.IndexOf
	p.Completion.Tail.StartsWith = c.StartsWith
	p.Page.StartsWith = c.StartsWith
	if p.Page.WebTemplate != nil {
		web := *p.Page.WebTemplate
		web.Template.IndexOf = c.IndexOf
		p.Page.WebTemplate = &web
	}
	return p
}
