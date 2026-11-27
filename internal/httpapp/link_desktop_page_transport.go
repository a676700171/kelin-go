package httpapp

import (
	"errors"
	"slices"

	"kelin-go/internal/legacy"
)

var errLinkDesktopPageTransportPending = errors.New("CLR2 Page transport adapter incomplete")

// This identifies a framework failure, not its unimplemented native response text.
type linkDesktopPageFrameworkFailure struct {
	Type      string
	Operation string
}

func (e *linkDesktopPageFrameworkFailure) Error() string { return e.Type + ": " + e.Operation }

type linkDesktopPageValueCollection struct {
	GetValues func(legacy.Text) ([]legacy.Text, error)
	Get       func(legacy.Text) (legacy.Text, error)
}

type linkDesktopPageTransportRequest struct {
	QueryStringText func() (legacy.Text, error)
	HttpVerb        func() (int32, error)
	HasForm         func() (bool, error)
	Form            func() (*linkDesktopPageValueCollection, error)
	HasQueryString  func() (bool, error)
	QueryString     func() (*linkDesktopPageValueCollection, error)
}

// Tokens represent CLR Type identity; caller must share the token for the same Type.
type linkDesktopPageTypeToken struct{ name string }

type linkDesktopPageTransportHandler struct {
	GetType func() (*linkDesktopPageTypeToken, error)
}

type linkDesktopPageTransportContext struct {
	Request            func() (*linkDesktopPageTransportRequest, error)
	PreventPostBack    func() (bool, error)
	ServerExecuteDepth func() (int32, error)
	Handler            func() (*linkDesktopPageTransportHandler, error)
}

type linkDesktopPageTransportSteps struct {
	Context                 func() (*linkDesktopPageTransportContext, error)
	Request                 func() (*linkDesktopPageTransportRequest, error)
	CollectionBasedOnMethod func(bool) (*linkDesktopPageValueCollection, error)
	RedirectAssignment      legacy.Text
}

func linkDesktopPageCollectionBasedOnMethod(get func() (*linkDesktopPageTransportRequest, error), secondTry bool) (*linkDesktopPageValueCollection, error) {
	read := func() (*linkDesktopPageTransportRequest, error) {
		if get == nil {
			return nil, errLinkDesktopPageTransportPending
		}
		request, err := get()
		if err == nil && request == nil {
			err = &linkDesktopPageFrameworkFailure{Type: "System.NullReferenceException", Operation: "Page._request collection receiver"}
		}
		return request, err
	}
	request, err := read()
	if err != nil {
		return nil, err
	}
	if request.HttpVerb == nil {
		return nil, errLinkDesktopPageTransportPending
	}
	verb, err := request.HttpVerb()
	if err != nil {
		return nil, err
	}
	// System.Web.HttpVerb.POST is the original enum value 5, not a new POST gate.
	post := verb == 5
	if !secondTry {
		request, err = read()
		if err != nil {
			return nil, err
		}
		present := request.HasQueryString
		if post {
			present = request.HasForm
		}
		if present == nil {
			return nil, errLinkDesktopPageTransportPending
		}
		exists, err := present()
		if err != nil || !exists {
			return nil, err
		}
	}
	request, err = read()
	if err != nil {
		return nil, err
	}
	collection := request.QueryString
	if post {
		collection = request.Form
	}
	if collection == nil {
		return nil, errLinkDesktopPageTransportPending
	}
	return collection()
}

func linkDesktopPageContext(get func() (*linkDesktopPageTransportContext, error)) (*linkDesktopPageTransportContext, error) {
	if get == nil {
		return nil, errLinkDesktopPageTransportPending
	}
	context, err := get()
	if err == nil && context == nil {
		err = &linkDesktopPageFrameworkFailure{Type: "System.NullReferenceException", Operation: "Page.Context receiver"}
	}
	return context, err
}

func linkDesktopPageDeterminePostBackMode(steps linkDesktopPageTransportSteps) (*linkDesktopPageValueCollection, error) {
	context, err := linkDesktopPageContext(steps.Context)
	if err != nil {
		return nil, err
	}
	if context.Request == nil {
		return nil, errLinkDesktopPageTransportPending
	}
	request, err := context.Request()
	if err != nil || request == nil {
		return nil, err
	}
	context, err = linkDesktopPageContext(steps.Context)
	if err != nil {
		return nil, err
	}
	if context.PreventPostBack == nil {
		return nil, errLinkDesktopPageTransportPending
	}
	prevent, err := context.PreventPostBack()
	if err != nil || prevent {
		return nil, err
	}
	if steps.CollectionBasedOnMethod == nil {
		return nil, errLinkDesktopPageTransportPending
	}
	collection, err := steps.CollectionBasedOnMethod(false)
	if err != nil || collection == nil {
		return nil, err
	}
	if collection.GetValues == nil {
		return nil, errLinkDesktopPageTransportPending
	}
	unnamed, err := collection.GetValues(nil)
	if err != nil {
		return nil, err
	}
	viewState := legacy.TextFromString("__VIEWSTATE")
	eventTarget := legacy.TextFromString("__EVENTTARGET")
	indicator := false
	for _, value := range unnamed {
		if value == nil {
			return nil, &linkDesktopPageFrameworkFailure{Type: "System.NullReferenceException", Operation: "null-key value.StartsWith"}
		}
		if (len(value) >= len(viewState) && slices.Equal(value[:len(viewState)], viewState)) || slices.Equal(value, eventTarget) {
			indicator = true
			break
		}
	}
	if collection.Get == nil {
		return nil, errLinkDesktopPageTransportPending
	}
	for _, name := range []legacy.Text{viewState, legacy.TextFromString("__VIEWSTATEFIELDCOUNT"), eventTarget} {
		value, err := collection.Get(name)
		if err != nil {
			return nil, err
		}
		// A nonnull empty CLR String is a postback indicator.
		if value != nil {
			indicator = true
			break
		}
	}
	if !indicator {
		return nil, nil
	}
	if steps.Request == nil {
		return nil, errLinkDesktopPageTransportPending
	}
	request, err = steps.Request()
	if err != nil {
		return nil, err
	}
	if request == nil {
		return nil, &linkDesktopPageFrameworkFailure{Type: "System.NullReferenceException", Operation: "Page.Request.QueryStringText"}
	}
	if request.QueryStringText == nil {
		return nil, errLinkDesktopPageTransportPending
	}
	query, err := request.QueryStringText()
	if err != nil {
		return nil, err
	}
	if query == nil {
		return nil, &linkDesktopPageFrameworkFailure{Type: "System.NullReferenceException", Operation: "QueryStringText.IndexOf"}
	}
	if steps.RedirectAssignment == nil {
		return nil, errLinkDesktopPageTransportPending
	}
	for i := 0; i+len(steps.RedirectAssignment) <= len(query); i++ {
		if slices.Equal(query[i:i+len(steps.RedirectAssignment)], steps.RedirectAssignment) {
			return nil, nil
		}
	}
	return collection, nil
}

type linkDesktopPagePostBackState struct {
	RequestValues                  *linkDesktopPageValueCollection
	CrossPagePostBack              bool
	PageFlag8                      bool
	ViewStateMacErrorWasSuppressed func() (bool, error)
	Context                        func() (*linkDesktopPageTransportContext, error)
	GetType                        func() (*linkDesktopPageTypeToken, error)
	LayoutChanged                  bool
}

func linkDesktopPageIsPostBack(state linkDesktopPagePostBackState) (bool, error) {
	if state.RequestValues == nil {
		return false, nil
	}
	if state.CrossPagePostBack {
		return true, nil
	}
	if state.PageFlag8 {
		return false, nil
	}
	if state.ViewStateMacErrorWasSuppressed == nil {
		return false, errLinkDesktopPageTransportPending
	}
	suppressed, err := state.ViewStateMacErrorWasSuppressed()
	if err != nil || suppressed {
		return false, err
	}
	context, err := linkDesktopPageContext(state.Context)
	if err != nil {
		return false, err
	}
	if context.ServerExecuteDepth == nil {
		return false, errLinkDesktopPageTransportPending
	}
	depth, err := context.ServerExecuteDepth()
	if err != nil {
		return false, err
	}
	if depth > 0 {
		context, err = linkDesktopPageContext(state.Context)
		if err != nil {
			return false, err
		}
		if context.Handler == nil {
			return false, errLinkDesktopPageTransportPending
		}
		handler, err := context.Handler()
		if err != nil || handler == nil {
			return false, err
		}
		if state.GetType == nil {
			return false, errLinkDesktopPageTransportPending
		}
		pageType, err := state.GetType()
		if err != nil {
			return false, err
		}
		context, err = linkDesktopPageContext(state.Context)
		if err != nil {
			return false, err
		}
		if context.Handler == nil {
			return false, errLinkDesktopPageTransportPending
		}
		handler, err = context.Handler()
		if err != nil {
			return false, err
		}
		if handler == nil {
			return false, &linkDesktopPageFrameworkFailure{Type: "System.NullReferenceException", Operation: "fresh Handler.GetType"}
		}
		if handler.GetType == nil || pageType == nil {
			return false, errLinkDesktopPageTransportPending
		}
		handlerType, err := handler.GetType()
		if err != nil {
			return false, err
		}
		if handlerType == nil {
			return false, errLinkDesktopPageTransportPending
		}
		if pageType != handlerType {
			return false, nil
		}
	}
	return !state.LayoutChanged, nil
}
