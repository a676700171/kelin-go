package auth

import "time"

// ClassInfo is the full class_DAL.GetModel projection, not a tree-list row.
type ClassInfo struct {
	ClassID    int64     `legacy:"classid"`
	ParentID   int64     `legacy:"childid"`
	UserID     int64     `legacy:"userid"`
	Name       string    `legacy:"classname"`
	TypeID     int64     `legacy:"typeid"`
	Position   string    `legacy:"position"`
	SmallImg   string    `legacy:"smallimg"`
	SiteImg    string    `legacy:"siteimg"`
	SiteList   int64     `legacy:"sitelist"`
	RowRemark  string    `legacy:"siterowremark"`
	DownTip    string    `legacy:"sitedowntip"`
	Hits       int64     `legacy:"hits"`
	ArticleNum int64     `legacy:"articlenum"`
	Admin      string    `legacy:"adminusername"`
	Introduce  string    `legacy:"introduce"`
	Rank       int64     `legacy:"rank"`
	Created    time.Time `legacy:"creatdate"`
	IsModel    int64     `legacy:"ismodel"`
	IsHidden   int64     `legacy:"ishidden"`
	Password   string    `legacy:"password"`
	NeedMoney  string    `legacy:"needMoney"`
	SubMoney   string    `legacy:"subMoney"`
	AllowUser  string    `legacy:"allowUser"`
	TopicID    string    `legacy:"topicID"`
	BBSFace    string    `legacy:"bbsFace"`
	BBSType    string    `legacy:"bbsType"`
	TypeName   string    `legacy:"typeName"`
	TypePath   string    `legacy:"typePath"`
	Total      int64     `legacy:"total"`
}
