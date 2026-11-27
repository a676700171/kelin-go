package auth

import (
	"errors"
	"time"

	"kelin-go/internal/legacy"
)

// WAPClassModel retains constructor null strings until the original setters
// run. ClassInfo is the DAL projection, where DBNull.ToString becomes empty.
type WAPClassModel struct {
	ClassID     int64       `legacy:"classid"`
	ParentID    int64       `legacy:"childid"`
	UserID      int64       `legacy:"userid"`
	Name        legacy.Text `legacy:"classname"`
	TypeID      int64       `legacy:"typeid"`
	Position    legacy.Text `legacy:"position"`
	SmallImg    legacy.Text `legacy:"smallimg"`
	SiteImg     legacy.Text `legacy:"siteimg"`
	SiteList    int64       `legacy:"sitelist"`
	RowRemark   legacy.Text `legacy:"siterowremark"`
	DownTip     legacy.Text `legacy:"sitedowntip"`
	Hits        int64       `legacy:"hits"`
	ArticleNum  int64       `legacy:"articlenum"`
	Admin       legacy.Text `legacy:"adminusername"`
	Introduce   legacy.Text `legacy:"introduce"`
	Rank        int64       `legacy:"rank"`
	Created     time.Time   `legacy:"creatdate"`
	IsModel     int64       `legacy:"ismodel"`
	IsHidden    int64       `legacy:"ishidden"`
	Password    legacy.Text `legacy:"password"`
	NeedMoney   legacy.Text `legacy:"needMoney"`
	SubMoney    legacy.Text `legacy:"subMoney"`
	AllowUser   legacy.Text `legacy:"allowUser"`
	TopicID     legacy.Text `legacy:"topicID"`
	BBSFace     legacy.Text `legacy:"bbsFace"`
	BBSType     legacy.Text `legacy:"bbsType"`
	HangBiaoShi int64       `legacy:"HangBiaoShi"`
	TypeName    legacy.Text `legacy:"typeName"`
	TypePath    legacy.Text `legacy:"typePath"`
	Total       int64       `legacy:"total"`
}

func NewWAPClassModel() *WAPClassModel {
	return &WAPClassModel{Created: time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())}
}

// Hydration is not a new record; GetModel leaves HangBiaoShi at its constructor
// value and assigns all projected strings, including empty DBNull text.
func WAPClassModelFromInfo(c *ClassInfo) *WAPClassModel {
	if c == nil {
		return nil
	}
	return &WAPClassModel{
		ClassID: c.ClassID, ParentID: c.ParentID, UserID: c.UserID, Name: legacy.TextFromString(c.Name),
		TypeID: c.TypeID, Position: legacy.TextFromString(c.Position), SmallImg: legacy.TextFromString(c.SmallImg), SiteImg: legacy.TextFromString(c.SiteImg),
		SiteList: c.SiteList, RowRemark: legacy.TextFromString(c.RowRemark), DownTip: legacy.TextFromString(c.DownTip), Hits: c.Hits, ArticleNum: c.ArticleNum,
		Admin: legacy.TextFromString(c.Admin), Introduce: legacy.TextFromString(c.Introduce), Rank: c.Rank, Created: c.Created, IsModel: c.IsModel, IsHidden: c.IsHidden,
		Password: legacy.TextFromString(c.Password), NeedMoney: legacy.TextFromString(c.NeedMoney), SubMoney: legacy.TextFromString(c.SubMoney), AllowUser: legacy.TextFromString(c.AllowUser),
		TopicID: legacy.TextFromString(c.TopicID), BBSFace: legacy.TextFromString(c.BBSFace), BBSType: legacy.TextFromString(c.BBSType),
		TypeName: legacy.TextFromString(c.TypeName), TypePath: legacy.TextFromString(c.TypePath), Total: c.Total,
	}
}

type WAPClassSite struct {
	Name, Position, SiteImg, UpTip, DownTip, RowRemark legacy.Text
	ListFlag                                           int64
}

func WAPClassSiteFromInfo(site *SiteInfo) *WAPClassSite {
	if site == nil {
		return nil
	}
	return &WAPClassSite{Name: legacy.TextFromString(site.SiteName), Position: legacy.TextFromString(site.SitePosition), SiteImg: legacy.TextFromString(site.SiteImg),
		UpTip: legacy.TextFromString(site.SiteUpTip), DownTip: legacy.TextFromString(site.SiteDownTip), RowRemark: legacy.TextFromString(site.SiteRowRemark), ListFlag: site.SiteListFlag}
}

type WAPClassPageState struct {
	Model                            *WAPClassModel
	Site                             *WAPClassSite
	SiteID, ClassID, SID1, SID2, SID legacy.Text
}

type WAPClassPageSteps struct {
	Lookup   func(site, column legacy.Text) (*WAPClassModel, error)
	Request  func() error
	PathInfo func() (legacy.Text, error)
	IndexOf  WAPCultureIndexOf
	// nil means the original ShowTipInfo returned, not authorization. The HTTP
	// boundary must supply nonlocal Response.End semantics after rendering it.
	ShowTip func(message, url legacy.Text) error
}

var ErrWAPClassContextNull = errors.New("original class context dereferenced a null model or path")

// ApplyWAPClassPage runs states 201/114 through lookup and missing-column
// handling, stopping before the legacy license and remaining Base_Load states.
func ApplyWAPClassPage(s *WAPClassPageState, steps WAPClassPageSteps) error {
	if s == nil || steps.Lookup == nil || steps.Request == nil || steps.PathInfo == nil || steps.IndexOf == nil || steps.ShowTip == nil {
		return errors.New("WAP class page dependencies are missing")
	}
	s.SID = concatWAPGateText(s.SID1, s.SID2)
	if textEqual(s.ClassID, "0") {
		if s.Model == nil {
			return ErrWAPClassContextNull
		}
		clearWAPClassAccess(s.Model)
		if s.Site == nil {
			return ErrWAPClassContextNull
		}
		c, site := s.Model, s.Site
		c.Name, c.Position, c.SiteImg = site.Name, site.Position, site.SiteImg
		c.Introduce, c.DownTip, c.RowRemark, c.SiteList = site.UpTip, site.DownTip, site.RowRemark, site.ListFlag
		return nil
	}
	model, err := steps.Lookup(s.SiteID, s.ClassID)
	if err != nil {
		return err
	}
	s.Model = model
	if model != nil {
		return nil
	}
	if err = steps.Request(); err != nil {
		return err
	}
	path, err := steps.PathInfo()
	if err != nil {
		return err
	}
	if path == nil {
		return ErrWAPClassContextNull
	}
	rizhi, err := steps.IndexOf(path, legacy.TextFromString("rizhi"))
	if err != nil {
		return err
	}
	if rizhi < 0 {
		album, err := steps.IndexOf(path, legacy.TextFromString("album"))
		if err != nil {
			return err
		}
		if album < 0 {
			return steps.ShowTip(legacy.TextFromString("\u65e0\u6548\u680f\u76ee\uff01\u53ef\u80fd\u680f\u76ee\u5df2\u5220\u9664\uff0c\u5982\u679c\u4f60\u662f\u7ba1\u7406\u5458\uff0c\u4f60\u9700\u8981\u7528IE\u767b\u5f55WEB\u540e\u53f0\u7ba1\u7406(\u5982\u5220\u9664\uff0c\u4fee\u6539\u7b49)\uff01"), legacy.Text{})
		}
	}
	// The original exception is limited to rizhi/album paths. It constructs a
	// fresh default model, not a site-title root and not the failed lookup row.
	s.Model = NewWAPClassModel()
	s.ClassID = legacy.TextFromString("0")
	clearWAPClassAccess(s.Model)
	return nil
}

func clearWAPClassAccess(c *WAPClassModel) {
	c.ClassID, c.ParentID, c.IsModel = 0, 0, 0
	c.NeedMoney, c.Password, c.AllowUser, c.Admin = legacy.Text{}, legacy.Text{}, legacy.Text{}, legacy.Text{}
}
