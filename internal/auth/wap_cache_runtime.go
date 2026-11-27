package auth

import (
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"kelin-go/internal/legacy"
)

// Other content-list values are opaque until their existing model adapters are
// bound. ClearData* never inspects, replaces or fabricates those values.
type WAPCacheRuntime struct {
	Config                                         func(legacy.Text) (legacy.Text, error)
	Connection                                     func(legacy.Text) (WAPToolConnection, error)
	Clock                                          func() (time.Time, error)
	IndexOf                                        WAPCultureIndexOf
	once                                           sync.Once
	err                                            error
	initializer                                    func() error
	instance                                       atomic.Pointer[legacy.Text]
	connection                                     atomic.Pointer[wapToolConnectionSlot]
	enabled, interval, killNone, order, weatherDay atomic.Pointer[legacy.Text]
	hour                                           atomic.Int32
	Temp, Weather                                  atomic.Pointer[WAPDictionary[legacy.Text]]
	Classes                                        atomic.Pointer[WAPDictionary[*WAPClassList]]
	Article, BBS, BBSRe                            atomic.Pointer[WAPDictionary[any]]
	WML                                            atomic.Pointer[WAPDictionary[*WAPWMLContentList]]
}

type WAPToolInitializationError struct{ Cause error }

func (e *WAPToolInitializationError) Error() string {
	return "original WapTool static initialization failed"
}
func (e *WAPToolInitializationError) Unwrap() error   { return e.Cause }
func (e *WAPToolInitializationError) CLRType() string { return "System.TypeInitializationException" }

func (r *WAPCacheRuntime) Ensure() error {
	if r == nil {
		return wapLoadInputPending("WapTool cache runtime")
	}
	r.once.Do(func() {
		initialize := r.initialize
		if r.initializer != nil {
			initialize = r.initializer
		}
		if err := initialize(); err != nil {
			r.err = &WAPToolInitializationError{Cause: err}
		}
	})
	return r.err
}

func (r *WAPCacheRuntime) initialize() error {
	if r.Config == nil || r.Connection == nil || r.Clock == nil {
		return wapLoadInputPending("WapTool static config/connection/clock")
	}
	instance, err := r.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	r.instance.Store(&instance)
	connection, err := r.Connection(instance)
	if err != nil {
		return err
	}
	r.connection.Store(&wapToolConnectionSlot{connection})
	// Preserve this read boundary, but never bind its value to authorization.
	if _, err = r.Config(legacy.TextFromString("KL_License")); err != nil {
		return err
	}
	for _, field := range []struct {
		name string
		out  *atomic.Pointer[legacy.Text]
	}{
		{"KL_Kill_None", &r.killNone}, {"KL_OpenCache", &r.enabled}, {"KL_OpenCacheTime", &r.interval}, {"KL_OrderByNew", &r.order},
	} {
		value, err := r.Config(legacy.TextFromString(field.name))
		if err != nil {
			return err
		}
		field.out.Store(&value)
	}
	now, err := r.Clock()
	if err != nil {
		return err
	}
	r.hour.Store(int32(now.In(legacy.Shanghai()).Hour()))
	r.Weather.Store(&WAPDictionary[legacy.Text]{})
	r.Temp.Store(&WAPDictionary[legacy.Text]{})
	r.Classes.Store(&WAPDictionary[*WAPClassList]{})
	r.BBS.Store(&WAPDictionary[any]{})
	r.BBSRe.Store(&WAPDictionary[any]{})
	r.Article.Store(&WAPDictionary[any]{})
	r.WML.Store(&WAPDictionary[*WAPWMLContentList]{})
	now, err = r.Clock()
	if err != nil {
		return err
	}
	day := legacy.TextFromString(strconv.Itoa(now.In(legacy.Shanghai()).Day()))
	r.weatherDay.Store(&day)
	return nil
}

func (r *WAPCacheRuntime) InstanceName() (legacy.Text, error) {
	if err := r.Ensure(); err != nil {
		return nil, err
	}
	return wapAtomicCacheText(&r.instance), nil
}

// The original public static field can be replaced independently of config.
func (r *WAPCacheRuntime) SetInstanceName(value legacy.Text) error {
	if err := r.Ensure(); err != nil {
		return err
	}
	r.instance.Store(&value)
	return nil
}

func wapAtomicCacheText(value *atomic.Pointer[legacy.Text]) legacy.Text {
	if p := value.Load(); p != nil {
		return *p
	}
	return nil
}

func (r *WAPCacheRuntime) cacheText(name string) (*atomic.Pointer[legacy.Text], error) {
	if err := r.Ensure(); err != nil {
		return nil, err
	}
	switch name {
	case "enabled":
		return &r.enabled, nil
	case "interval":
		return &r.interval, nil
	case "killNone":
		return &r.killNone, nil
	default:
		return nil, wapLoadInputPending("unknown WapTool cache field")
	}
}

func (r *WAPCacheRuntime) Text(name string) (legacy.Text, error) {
	p, err := r.cacheText(name)
	if err != nil {
		return nil, err
	}
	return wapAtomicCacheText(p), nil
}

func (r *WAPCacheRuntime) Fields() *SIDCacheFields {
	return &SIDCacheFields{
		Text: r.Text,
		SetText: func(name string, value legacy.Text) error {
			p, err := r.cacheText(name)
			if err != nil {
				return err
			}
			p.Store(&value)
			return nil
		},
		Hour: func() (int32, error) {
			if err := r.Ensure(); err != nil {
				return 0, err
			}
			return r.hour.Load(), nil
		},
		SetHour: func(hour int32) error {
			if err := r.Ensure(); err != nil {
				return err
			}
			r.hour.Store(hour)
			return nil
		},
	}
}

func (r *WAPCacheRuntime) ClassCache() (*WAPLiveIndexCache, error) {
	if err := r.Ensure(); err != nil {
		return nil, err
	}
	d := r.Classes.Load()
	if d == nil {
		return nil, nil
	}
	return &WAPLiveIndexCache{
		Get: func(key legacy.Text, out **WAPClassList) error {
			value, _, err := d.TryGet(key)
			if err != nil {
				return err
			}
			if out == nil {
				return legacy.ErrCLRNullString
			}
			*out = value
			return nil
		},
		Add: d.Add,
	}, nil
}

func (r *WAPCacheRuntime) LookupTemp(key legacy.Text) (legacy.Text, error) {
	if err := r.Ensure(); err != nil {
		return nil, err
	}
	value, _, err := r.Temp.Load().TryGet(key)
	return value, err
}

func (r *WAPCacheRuntime) AddTemp(key, value legacy.Text) error {
	if err := r.Ensure(); err != nil {
		return err
	}
	return r.Temp.Load().Add(key, value)
}

func (r *WAPCacheRuntime) midSteps(p WAPMidSteps) WAPMidSteps {
	p.OpenCache = func() (legacy.Text, error) { return r.Text("enabled") }
	p.LookupCache, p.AddCache = r.LookupTemp, r.AddTemp
	return p
}

// Static initialization precedes entry into GetAllMid's own catch. Culture,
// GetTitle and the surrounding ToWML pipeline still require real adapters.
func (r *WAPCacheRuntime) GetAllMid(input WAPMidInput, p WAPMidSteps) (legacy.Text, error) {
	if err := r.Ensure(); err != nil {
		return nil, err
	}
	return GetWAPAllMid(input, r.midSteps(p))
}

func (r *WAPCacheRuntime) Clear(kind SIDCacheKind, key string) error {
	return r.ClearText(kind, legacy.TextFromString(key))
}

func (r *WAPCacheRuntime) ClearText(kind SIDCacheKind, key legacy.Text) error {
	if err := r.Ensure(); err != nil {
		return err
	}
	switch kind {
	case SIDCacheTemp:
		return clearWAPDictionary(r.Temp.Load, key, r.IndexOf)
	case SIDCacheArticle:
		return clearWAPDictionary(r.Article.Load, key, r.IndexOf)
	case SIDCacheBBS:
		return clearWAPDictionary(r.BBS.Load, key, r.IndexOf)
	case SIDCacheBBSRe:
		return clearWAPDictionary(r.BBSRe.Load, key, r.IndexOf)
	case SIDCacheClass:
		return clearWAPDictionary(r.Classes.Load, key, r.IndexOf)
	default:
		return fmt.Errorf("%w: unknown ClearData kind", ErrWAPLoadInputPending)
	}
}

func (r *WAPCacheRuntime) BindHomepage(p WAPHomepageSteps) WAPHomepageSteps {
	p.Input.Prelude.Cache = nil
	p.Input.Prelude.Fields = r.Fields()
	p.Input.Prelude.Clock = r.Clock
	p.Input.Prelude.ClearCache = r.Clear
	p.Page.OpenCache = func() (legacy.Text, error) { return r.Text("enabled") }
	p.Page.Cache = r.ClassCache
	p.Completion.Tail.KillNone = func() (legacy.Text, error) { return r.Text("killNone") }
	if original := p.Input.Source.RequestValue; original != nil {
		p.Input.Source.RequestValue = func(name legacy.Text) (legacy.Text, error) {
			if err := r.Ensure(); err != nil {
				return nil, err
			}
			return original(name)
		}
	}
	if original := p.Bootstrap.FormatError; original != nil {
		p.Bootstrap.FormatError = func(value legacy.Text) (legacy.Text, error) {
			if err := r.Ensure(); err != nil {
				return nil, err
			}
			return original(value)
		}
	}
	return p
}
