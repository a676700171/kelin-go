package auth

import (
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	"kelin-go/internal/legacy"
)

type WAPAlbumUploadReferenceCacheSteps struct {
	Config     func(legacy.Text) (legacy.Text, error)
	Connection func(legacy.Text) (WAPToolConnection, error)
	Clock      func() (time.Time, error)
	IndexOf    WAPCultureIndexOf
}

// This owner is created once per opted-in deployment, not once per request.
// Its fresh common cache uses the complete S initializer from its first read.
type WAPAlbumUploadReferenceCache struct {
	cache                                  *WAPCacheRuntime
	other, license, rewrite, admin, filter atomic.Pointer[legacy.Text]
	systemDenied                           atomic.Pointer[legacy.Text]
	kuaidi                                 atomic.Pointer[WAPDictionary[legacy.Text]]
	rep                                    atomic.Int32
}

const wapAlbumUploadReferenceSystemDenied = "|ashx|stm|shtml|ad|adprototype|asa|asax|ascx|ashx|asmx|axd|browser|cd|cdx|cer|compiled|confi|cs|csproj|dd|exclude|idc|java|jsl|ldb|ldd|lddprototype|ldf|licx|master|mdb|mdf|msgx|refresh|rem|resources|resx|sd|sdm|shtm|shtml|sitemap|skin|soap|stm|svc|vb|vbproj|vjsproj|vsdisco|webinfo|asp|jsp|asa|asax|cer|cdx|htr|php|aspx|shtml|config|exe|mdb|html|htm|xhtml|xml|xsl|svg|swf|js|mjs|css|json|jar|bat|cmd|com|dll|msi|ps1|psm1|reg|scr|sh|py|pl|rb|cgi"

func NewWAPAlbumUploadReferenceCache(p WAPAlbumUploadReferenceCacheSteps) *WAPAlbumUploadReferenceCache {
	r := &WAPAlbumUploadReferenceCache{cache: &WAPCacheRuntime{Config: p.Config, Connection: p.Connection, Clock: p.Clock, IndexOf: p.IndexOf}}
	r.cache.initializer = r.initialize
	return r
}

// Common returns the same cache pointer without initializing or copying it.
func (r *WAPAlbumUploadReferenceCache) Common() *WAPCacheRuntime {
	if r == nil {
		return nil
	}
	return r.cache
}

func (r *WAPAlbumUploadReferenceCache) initialize() error {
	read := func(name string, out *atomic.Pointer[legacy.Text]) error {
		if r.cache.Config == nil {
			return wapLoadInputPending("S WapTool static config")
		}
		value, err := r.cache.Config(legacy.TextFromString(name))
		if err != nil {
			return err
		}
		value = slices.Clone(value)
		out.Store(&value)
		return nil
	}
	if err := read("InstanceName", &r.cache.instance); err != nil {
		return err
	}
	if err := read("KL_ARTICLE_SQLCONN", &r.other); err != nil {
		return err
	}
	if r.cache.Connection == nil {
		return wapLoadInputPending("S WapTool static connection")
	}
	connection, err := r.cache.Connection(wapAtomicCacheText(&r.cache.instance))
	if err != nil {
		return err
	}
	r.cache.connection.Store(&wapToolConnectionSlot{connection})
	for _, field := range []struct {
		name string
		out  *atomic.Pointer[legacy.Text]
	}{
		{"KL_License", &r.license}, {"KL_Kill_None", &r.cache.killNone},
		{"KL_OpenCache", &r.cache.enabled}, {"KL_OpenCacheTime", &r.cache.interval},
		{"KL_OrderByNew", &r.cache.order}, {"ISAPI_Rewrite3_Open", &r.rewrite},
		{"KL_Admin_Path", &r.admin}, {"KL_Filter_All", &r.filter},
	} {
		if err := read(field.name, field.out); err != nil {
			return err
		}
	}
	if r.cache.Clock == nil {
		return wapLoadInputPending("S WapTool static clock")
	}
	now, err := r.cache.Clock()
	if err != nil {
		return err
	}
	r.cache.hour.Store(int32(now.In(legacy.Shanghai()).Hour()))
	r.cache.Weather.Store(&WAPDictionary[legacy.Text]{})
	r.cache.Temp.Store(&WAPDictionary[legacy.Text]{})
	r.cache.Classes.Store(&WAPDictionary[*WAPClassList]{})
	r.cache.BBS.Store(&WAPDictionary[any]{})
	r.cache.BBSRe.Store(&WAPDictionary[any]{})
	r.cache.Article.Store(&WAPDictionary[any]{})
	r.cache.WML.Store(&WAPDictionary[*WAPWMLContentList]{})
	r.kuaidi.Store(&WAPDictionary[legacy.Text]{})
	now, err = r.cache.Clock()
	if err != nil {
		return err
	}
	day := legacy.TextFromString(strconv.Itoa(now.In(legacy.Shanghai()).Day()))
	r.cache.weatherDay.Store(&day)
	r.rep.Store(0)
	denied := legacy.TextFromString(wapAlbumUploadReferenceSystemDenied)
	r.systemDenied.Store(&denied)
	return nil
}

func (r *WAPAlbumUploadReferenceCache) field(name string) (*atomic.Pointer[legacy.Text], error) {
	if r == nil || r.cache == nil {
		return nil, wapLoadInputPending("S WapTool static owner")
	}
	if err := r.cache.Ensure(); err != nil {
		return nil, err
	}
	switch name {
	case "InstanceName_other":
		return &r.other, nil
	case "regcode":
		return &r.license, nil
	case "ISAPI_Rewrite3_Open":
		return &r.rewrite, nil
	case "KL_Admin_Path":
		return &r.admin, nil
	case "KL_Filter_All":
		return &r.filter, nil
	case "KL_NotDownAndUpload_SYS":
		return &r.systemDenied, nil
	default:
		return nil, wapLoadInputPending("unknown S WapTool static field")
	}
}

func (r *WAPAlbumUploadReferenceCache) Text(name string) (legacy.Text, error) {
	field, err := r.field(name)
	if err != nil {
		return nil, err
	}
	return slices.Clone(wapAtomicCacheText(field)), nil
}

func (r *WAPAlbumUploadReferenceCache) SetText(name string, value legacy.Text) error {
	field, err := r.field(name)
	if err != nil {
		return err
	}
	value = slices.Clone(value)
	field.Store(&value)
	return nil
}
