package render

import "kelin-go/internal/legacy"

// VirtualPath and worker identities remain host objects. Context/Request/
// Response getters are fresh at each original call site, not URL snapshots.
type LinkDesktopHtmlFormActionSteps struct {
	Host                           LinkDesktopHtmlHeadFormRenderSteps
	AttributeItem                  func(attributes any, key legacy.Text) (legacy.Text, error)
	DefaultButtonField             func(control any) (legacy.Text, error)
	StringIsNullOrEmpty            func(value legacy.Text) (bool, error)
	IgnoreFormActionAttribute      func() (bool, error)
	ContextRequest                 func(context any) (any, error)
	ContextResponse                func(context any) (any, error)
	ContextWorkerRequest           func(context any) (any, error)
	WorkerRewriteModuleEnabled     func(workerRequest any) (bool, error)
	ServerExecuteDepth             func(context any) (int32, error)
	ClientFilePath                 func(request any) (any, error)
	CurrentExecutionFilePathObject func(request any) (any, error)
	ReferenceEquals                func(left, right any) (bool, error)
	VirtualPathString              func(path any) (legacy.Text, error)
	MakeRelative                   func(clientPath, executionPath any) (any, error)
	StringLastIndexOfChar          func(value legacy.Text, ch uint16) (int32, error)
	StringSubstring                func(value legacy.Text, start int32) (legacy.Text, error)
	CookieMode                     func() (int32, error)
	UseCookieless                  func(context any, doRedirect bool, cookieMode int32) (bool, error)
	ApplyAppPathModifier           func(response any, value legacy.Text) (legacy.Text, error)
	ClientQueryString              func(page any) (legacy.Text, error)
	StringConcat3                  func(first, second, third legacy.Text) (legacy.Text, error)
}

func linkDesktopHtmlFormActionPending(stage string) error {
	return linkDesktopStandardControlPending("HtmlForm action " + stage)
}
func (p LinkDesktopHtmlFormActionSteps) context() (any, error) {
	if p.Host.Context == nil {
		return nil, linkDesktopHtmlFormActionPending("virtual Control.get_Context")
	}
	return p.Host.Context(p.Host.Control)
}
func (p LinkDesktopHtmlFormActionSteps) request() (any, error) {
	context, err := p.context()
	if err != nil {
		return nil, err
	}
	if p.ContextRequest == nil {
		return nil, linkDesktopHtmlFormActionPending("HttpContext.get_Request")
	}
	return p.ContextRequest(context)
}
func (p LinkDesktopHtmlFormActionSteps) response() (any, error) {
	context, err := p.context()
	if err != nil {
		return nil, err
	}
	if p.ContextResponse == nil {
		return nil, linkDesktopHtmlFormActionPending("HttpContext.get_Response")
	}
	return p.ContextResponse(context)
}
func (p LinkDesktopHtmlFormActionSteps) worker() (any, error) {
	context, err := p.context()
	if err != nil {
		return nil, err
	}
	if p.ContextWorkerRequest == nil {
		return nil, linkDesktopHtmlFormActionPending("HttpContext.get_WorkerRequest")
	}
	return p.ContextWorkerRequest(context)
}
func (p LinkDesktopHtmlFormActionSteps) property(name string, fallback legacy.Text) (legacy.Text, error) {
	if p.Host.Attributes == nil {
		return nil, linkDesktopHtmlFormActionPending("nonvirtual HtmlControl.get_Attributes")
	}
	attributes, err := p.Host.Attributes(p.Host.Control)
	if err != nil {
		return nil, err
	}
	if p.AttributeItem == nil {
		return nil, linkDesktopHtmlFormActionPending("AttributeCollection.get_Item")
	}
	value, err := p.AttributeItem(attributes, legacy.TextFromString(name))
	if err != nil {
		return nil, err
	}
	if value == nil {
		return fallback, nil
	}
	return value, nil
}

// Original get_Action RVA904148/28 bytes and get_Method RVA904340/28 bytes.
// They cache one item lookup and substitute defaults for null only.
func GetLinkDesktopHtmlFormActionProperty(p LinkDesktopHtmlFormActionSteps) (legacy.Text, error) {
	return p.property("action", legacy.Text{})
}
func GetLinkDesktopHtmlFormMethod(p LinkDesktopHtmlFormActionSteps) (legacy.Text, error) {
	return p.property("method", legacy.TextFromString("post"))
}
func GetLinkDesktopHtmlFormName(p LinkDesktopHtmlFormActionSteps) (legacy.Text, error) {
	return p.Host.uniqueID()
}

// Original get_DefaultButton RVA904212/21 bytes: final raw field read is fresh.
func GetLinkDesktopHtmlFormDefaultButton(p LinkDesktopHtmlFormActionSteps) (legacy.Text, error) {
	if p.DefaultButtonField == nil {
		return nil, linkDesktopHtmlFormActionPending("ldfld _defaultButton")
	}
	value, err := p.DefaultButtonField(p.Host.Control)
	if err != nil {
		return nil, err
	}
	if value == nil {
		return legacy.Text{}, nil
	}
	return p.DefaultButtonField(p.Host.Control)
}

// Original GetActionAttribute RVA904680/266 bytes. Explicit action short-circuits
// all context/query/cookie work unless the actual AppSettings getter ignores it.
func GetLinkDesktopHtmlFormActionAttribute(p LinkDesktopHtmlFormActionSteps) (legacy.Text, error) {
	action, err := GetLinkDesktopHtmlFormActionProperty(p)
	if err != nil {
		return nil, err
	}
	if p.StringIsNullOrEmpty == nil {
		return nil, linkDesktopHtmlFormActionPending("String.IsNullOrEmpty")
	}
	empty, err := p.StringIsNullOrEmpty(action)
	if err != nil {
		return nil, err
	}
	if !empty {
		if p.IgnoreFormActionAttribute == nil {
			return nil, linkDesktopHtmlFormActionPending("AppSettings.get_IgnoreFormActionAttribute")
		}
		ignore, err := p.IgnoreFormActionAttribute()
		if err != nil {
			return nil, err
		}
		if !ignore {
			return action, nil
		}
	}
	request, err := p.request()
	if err != nil {
		return nil, err
	}
	if p.ClientFilePath == nil {
		return nil, linkDesktopHtmlFormActionPending("HttpRequest.get_ClientFilePath")
	}
	clientPath, err := p.ClientFilePath(request)
	if err != nil {
		return nil, err
	}
	request, err = p.request()
	if err != nil {
		return nil, err
	}
	if p.CurrentExecutionFilePathObject == nil {
		return nil, linkDesktopHtmlFormActionPending("HttpRequest.get_CurrentExecutionFilePathObject")
	}
	executionPath, err := p.CurrentExecutionFilePathObject(request)
	if err != nil {
		return nil, err
	}
	worker, err := p.worker()
	if err != nil {
		return nil, err
	}
	useClient := false
	if worker != nil {
		worker, err = p.worker()
		if err != nil {
			return nil, err
		}
		if p.WorkerRewriteModuleEnabled == nil {
			return nil, linkDesktopHtmlFormActionPending("HttpWorkerRequest.get_IsRewriteModuleEnabled")
		}
		enabled, err := p.WorkerRewriteModuleEnabled(worker)
		if err != nil {
			return nil, err
		}
		if enabled {
			context, err := p.context()
			if err != nil {
				return nil, err
			}
			if p.ServerExecuteDepth == nil {
				return nil, linkDesktopHtmlFormActionPending("HttpContext.get_ServerExecuteDepth")
			}
			depth, err := p.ServerExecuteDepth(context)
			if err != nil {
				return nil, err
			}
			useClient = depth == 0
		}
	}
	if !useClient {
		if p.ReferenceEquals == nil {
			return nil, linkDesktopHtmlFormActionPending("Object.ReferenceEquals")
		}
		useClient, err = p.ReferenceEquals(executionPath, clientPath)
		if err != nil {
			return nil, err
		}
	}
	if useClient {
		if p.VirtualPathString == nil {
			return nil, linkDesktopHtmlFormActionPending("VirtualPath.get_VirtualPathString")
		}
		action, err = p.VirtualPathString(clientPath)
		if err != nil {
			return nil, err
		}
		if p.StringLastIndexOfChar == nil {
			return nil, linkDesktopHtmlFormActionPending("String.LastIndexOf(char47)")
		}
		lastSlash, err := p.StringLastIndexOfChar(action, 47)
		if err != nil {
			return nil, err
		}
		if lastSlash >= 0 {
			if p.StringSubstring == nil {
				return nil, linkDesktopHtmlFormActionPending("String.Substring(int32)")
			}
			action, err = p.StringSubstring(action, lastSlash+1)
			if err != nil {
				return nil, err
			}
		}
	} else {
		if p.MakeRelative == nil {
			return nil, linkDesktopHtmlFormActionPending("VirtualPath.MakeRelative")
		}
		executionPath, err = p.MakeRelative(clientPath, executionPath)
		if err != nil {
			return nil, err
		}
		if p.VirtualPathString == nil {
			return nil, linkDesktopHtmlFormActionPending("VirtualPath.get_VirtualPathString")
		}
		action, err = p.VirtualPathString(executionPath)
		if err != nil {
			return nil, err
		}
	}
	context, err := p.context()
	if err != nil {
		return nil, err
	}
	if p.CookieMode == nil {
		return nil, linkDesktopHtmlFormActionPending("FormsAuthentication.get_CookieMode")
	}
	mode, err := p.CookieMode()
	if err != nil {
		return nil, err
	}
	if p.UseCookieless == nil {
		return nil, linkDesktopHtmlFormActionPending("CookielessHelperClass.UseCookieless")
	}
	cookieless, err := p.UseCookieless(context, false, mode)
	if err != nil {
		return nil, err
	}
	if cookieless {
		request, err := p.request()
		if err != nil {
			return nil, err
		}
		if request != nil {
			response, err := p.response()
			if err != nil {
				return nil, err
			}
			if response != nil {
				response, err = p.response()
				if err != nil {
					return nil, err
				}
				if p.ApplyAppPathModifier == nil {
					return nil, linkDesktopHtmlFormActionPending("HttpResponse.ApplyAppPathModifier")
				}
				action, err = p.ApplyAppPathModifier(response, action)
				if err != nil {
					return nil, err
				}
			}
		}
	}
	page, err := p.Host.page()
	if err != nil {
		return nil, err
	}
	if p.ClientQueryString == nil {
		return nil, linkDesktopHtmlFormActionPending("Page.get_ClientQueryString")
	}
	query, err := p.ClientQueryString(page)
	if err != nil {
		return nil, err
	}
	empty, err = p.StringIsNullOrEmpty(query)
	if err != nil {
		return nil, err
	}
	if !empty {
		if p.StringConcat3 == nil {
			return nil, linkDesktopHtmlFormActionPending("String.Concat(string,string,string)")
		}
		action, err = p.StringConcat3(action, legacy.TextFromString("?"), query)
		if err != nil {
			return nil, err
		}
	}
	return action, nil
}
