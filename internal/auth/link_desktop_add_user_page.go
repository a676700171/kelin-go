package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrLinkDesktopAddUserPagePending = errors.New("original desktop addUser page dependency is pending")

func linkDesktopAddUserPagePending(stage string) error {
	return fmt.Errorf("%w: %s", ErrLinkDesktopAddUserPagePending, stage)
}

type LinkDesktopAddUserPageState struct {
	*BasePageState
	LinkDesktopAddUserSaveState
	Domain, LoadPageTime legacy.Text
}

type LinkDesktopAddUserPageConstructorSteps struct {
	Config func(legacy.Text) (legacy.Text, error)
	Base   BasePageInitSteps
}

func NewLinkDesktopAddUserPageState(owner *LinkDesktopAddUserStatics, p LinkDesktopAddUserPageConstructorSteps) (*LinkDesktopAddUserPageState, error) {
	s := &LinkDesktopAddUserPageState{BasePageState: &BasePageState{}}
	s.Statics = owner
	if p.Config == nil {
		return s, linkDesktopAddUserPagePending("derived GetAppString")
	}
	instance, err := p.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	s.InstanceName = cloneLinkDesktopAddUserSaveText(instance)
	s.Domain, s.LoadPageTime = legacy.Text{}, legacy.Text{}
	// BasePage performs its own fresh configuration/connection acquisition.
	return s, InitBasePage(s.BasePageState, p.Base)
}

type LinkDesktopAddUserPageStaticSteps struct {
	ReadBookID, ReadClassID   func() (legacy.Text, error)
	WriteBookID, WriteClassID func(legacy.Text) error
}

// Adapters retain complete native objects and control state; these are not
// reduced DataSet, DropDownList, ListItem, or FreeTextBox implementations.
type LinkDesktopAddUserPageControls struct {
	Dropdown, Title, URL, Editor func() (any, error)
	Items                        func(any) (any, error)
	ItemCount                    func(any) (int32, error)
	NewListItem                  func(legacy.Text, legacy.Text) (any, error)
	InsertItem                   func(any, int32, any) error
	FindByValue                  func(any, legacy.Text) (any, error)
	SetSelected                  func(any, bool) error
	SetSelectedIndex             func(any, int32) error
	SetSelectedValue             func(any, legacy.Text) error
	SetDataSource                func(any, any) error
	SetDataTextField             func(any, legacy.Text) error
	SetDataValueField            func(any, legacy.Text) error
	DataBind                     func(any) error
	SetText                      func(any, legacy.Text) error
}

type LinkDesktopAddUserLoadTypeSteps struct {
	UserID                func() (legacy.Text, error)
	NewBLL                func(legacy.Text) (any, error)
	GetListBySQL          func(any, legacy.Text) (any, error)
	Tables, Rows, Columns func(any) (any, error)
	TableAt               func(any, int32) (any, error)
	RowCount              func(any) (int32, error)
	ColumnAt              func(any, legacy.Text) (any, error)
	ColumnToString        func(any) (legacy.Text, error)
	Controls              LinkDesktopAddUserPageControls
}

type LinkDesktopAddUserExistingSteps struct {
	Static           LinkDesktopAddUserPageStaticSteps
	NewBLL           func(legacy.Text) (any, error)
	ConvertToInt64   func(legacy.Text) (int64, error)
	GetModel         func(any, int64) (any, error)
	GetModelText     func(any, string) (legacy.Text, error)
	GetModelInt64    func(any, string) (int64, error)
	Int64ToString    func(int64) (legacy.Text, error)
	ExceptionMessage func(error) (legacy.Text, error)
	Controls         LinkDesktopAddUserPageControls
}

type LinkDesktopAddUserPageSteps struct {
	Now               func() (any, error)
	Page              func() (any, error)
	IsPostBack        func(any) (bool, error)
	CheckManager      func(legacy.Text) error
	RequestValue      func(legacy.Text) (legacy.Text, error)
	Static            LinkDesktopAddUserPageStaticSteps
	Types             LinkDesktopAddUserLoadTypeSteps
	Existing          LinkDesktopAddUserExistingSteps
	Controls          LinkDesktopAddUserPageControls
	LoadTypes         func(*LinkDesktopAddUserPageState) error
	LoadExisting      func(*LinkDesktopAddUserPageState) (legacy.Text, error)
	Domain            func() (legacy.Text, error)
	SubtractDateTime  func(any, any) (any, error)
	TotalMilliseconds func(any) (float64, error)
	DoubleToString    func(float64) (legacy.Text, error)
}

func readLinkDesktopAddUserPageStatic(s *LinkDesktopAddUserPageState, p LinkDesktopAddUserPageStaticSteps, class bool) (legacy.Text, error) {
	get := p.ReadBookID
	if class {
		get = p.ReadClassID
	}
	if get != nil {
		value, err := get()
		return cloneLinkDesktopAddUserSaveText(value), err
	}
	if class {
		return s.Statics.ReadClassID()
	}
	return s.Statics.ReadBookID()
}

func writeLinkDesktopAddUserPageStatic(s *LinkDesktopAddUserPageState, p LinkDesktopAddUserPageStaticSteps, class bool, value legacy.Text) error {
	set := p.WriteBookID
	if class {
		set = p.WriteClassID
	}
	if set != nil {
		return set(cloneLinkDesktopAddUserSaveText(value))
	}
	if class {
		return s.Statics.WriteClassID(value)
	}
	return s.Statics.WriteBookID(value)
}

func linkDesktopAddUserPageObject(get func() (any, error), stage string) (any, error) {
	if get == nil {
		return nil, linkDesktopAddUserPagePending(stage + " field")
	}
	// A null receiver can be retained while a later setter RHS is evaluated.
	return get()
}

func linkDesktopAddUserPageGet(receiver any, get func(any) (any, error), stage string) (any, error) {
	if linkDesktopAddUserSaveNullObject(receiver) {
		return nil, linkDesktopAddUserSaveNull(stage)
	}
	if get == nil {
		return nil, linkDesktopAddUserPagePending(stage)
	}
	return get(receiver)
}

func linkDesktopAddUserPageSetText(receiver any, set func(any, legacy.Text) error, value legacy.Text, stage string) error {
	if linkDesktopAddUserSaveNullObject(receiver) {
		return linkDesktopAddUserSaveNull(stage)
	}
	if set == nil {
		return linkDesktopAddUserPagePending(stage)
	}
	return set(receiver, cloneLinkDesktopAddUserSaveText(value))
}

func linkDesktopAddUserPageInsert(c LinkDesktopAddUserPageControls, label legacy.Text) error {
	dropdown, err := linkDesktopAddUserPageObject(c.Dropdown, "ddl_type")
	if err != nil {
		return err
	}
	items, err := linkDesktopAddUserPageGet(dropdown, c.Items, "ddl_type.Items")
	if err != nil {
		return err
	}
	if c.NewListItem == nil {
		return linkDesktopAddUserPagePending("ListItem constructor")
	}
	item, err := c.NewListItem(cloneLinkDesktopAddUserSaveText(label), legacy.Text{})
	if err != nil {
		return err
	}
	if linkDesktopAddUserSaveNullObject(item) {
		return linkDesktopAddUserPagePending("ListItem constructor returned no object")
	}
	if linkDesktopAddUserSaveNullObject(items) {
		return linkDesktopAddUserSaveNull("ListItemCollection.Insert")
	}
	if c.InsertItem == nil {
		return linkDesktopAddUserPagePending("ListItemCollection.Insert")
	}
	return c.InsertItem(items, 0, item)
}

// BasePage/control creation and state/post-data loading remain separate.
// Save/back event dispatch follows this Page_Load at its original stage.
func LoadLinkDesktopAddUserPage(s *LinkDesktopAddUserPageState, p LinkDesktopAddUserPageSteps) error {
	if s == nil || s.BasePageState == nil {
		return linkDesktopAddUserPagePending("constructed addUser page")
	}
	if p.Now == nil {
		return linkDesktopAddUserPagePending("DateTime.Now")
	}
	first, err := p.Now()
	if err != nil {
		return err
	}
	page, err := linkDesktopAddUserPageObject(p.Page, "Control.Page")
	if err != nil {
		return err
	}
	if linkDesktopAddUserSaveNullObject(page) {
		return linkDesktopAddUserSaveNull("Page.IsPostBack")
	}
	if p.IsPostBack == nil {
		return linkDesktopAddUserPagePending("Page.IsPostBack")
	}
	postback, err := p.IsPostBack(page)
	if err != nil {
		return err
	}
	if !postback {
		if p.CheckManager == nil {
			return linkDesktopAddUserPagePending("BasePage.CheckManagerLvl")
		}
		if err := p.CheckManager(legacy.Text{}); err != nil {
			return err
		}
		if p.RequestValue == nil {
			return linkDesktopAddUserPagePending("BasePage.GetRequestValue")
		}
		book, err := p.RequestValue(legacy.TextFromString("bookid"))
		if err != nil {
			return err
		}
		if err := writeLinkDesktopAddUserPageStatic(s, p.Static, false, book); err != nil {
			return err
		}
		class, err := p.RequestValue(legacy.TextFromString("classid"))
		if err != nil {
			return err
		}
		if err := writeLinkDesktopAddUserPageStatic(s, p.Static, true, class); err != nil {
			return err
		}
		if p.LoadTypes != nil {
			err = p.LoadTypes(s)
		} else {
			err = LoadLinkDesktopAddUserTypes(s, p.Types)
		}
		if err != nil {
			return err
		}
		book, err = readLinkDesktopAddUserPageStatic(s, p.Static, false)
		if err != nil {
			return err
		}
		if !textEqual(book, "") {
			if p.LoadExisting != nil {
				_, err = p.LoadExisting(s)
			} else {
				_, err = LoadLinkDesktopAddUserExisting(s, p.Existing)
			}
			if err != nil {
				return err
			}
		}
		class, err = readLinkDesktopAddUserPageStatic(s, p.Static, true)
		if err != nil {
			return err
		}
		if !textEqual(class, "") {
			dropdown, err := linkDesktopAddUserPageObject(p.Controls.Dropdown, "ddl_type")
			if err != nil {
				return err
			}
			items, err := linkDesktopAddUserPageGet(dropdown, p.Controls.Items, "ddl_type.Items")
			if err != nil {
				return err
			}
			class, err = readLinkDesktopAddUserPageStatic(s, p.Static, true)
			if err != nil {
				return err
			}
			if linkDesktopAddUserSaveNullObject(items) {
				return linkDesktopAddUserSaveNull("ListItemCollection.FindByValue")
			}
			if p.Controls.FindByValue == nil {
				return linkDesktopAddUserPagePending("ListItemCollection.FindByValue")
			}
			item, err := p.Controls.FindByValue(items, class)
			if err != nil {
				return err
			}
			if linkDesktopAddUserSaveNullObject(item) {
				return linkDesktopAddUserSaveNull("ListItem.Selected")
			}
			if p.Controls.SetSelected == nil {
				return linkDesktopAddUserPagePending("ListItem.Selected")
			}
			if err := p.Controls.SetSelected(item, true); err != nil {
				return err
			}
		}
	}
	if p.Domain == nil {
		return linkDesktopAddUserPagePending("BasePage.Domain")
	}
	domain, err := p.Domain()
	if err != nil {
		return err
	}
	s.Domain = cloneLinkDesktopAddUserSaveText(domain)
	second, err := p.Now()
	if err != nil {
		return err
	}
	if p.SubtractDateTime == nil {
		return linkDesktopAddUserPagePending("DateTime subtraction")
	}
	span, err := p.SubtractDateTime(second, first)
	if err != nil {
		return err
	}
	if p.TotalMilliseconds == nil {
		return linkDesktopAddUserPagePending("TimeSpan.TotalMilliseconds")
	}
	ms, err := p.TotalMilliseconds(span)
	if err != nil {
		return err
	}
	if p.DoubleToString == nil {
		return linkDesktopAddUserPagePending("Double.ToString current culture")
	}
	formatted, err := p.DoubleToString(ms)
	if err != nil {
		return err
	}
	s.LoadPageTime = cloneLinkDesktopAddUserSaveText(formatted)
	return nil
}

func LoadLinkDesktopAddUserTypes(s *LinkDesktopAddUserPageState, p LinkDesktopAddUserLoadTypeSteps) error {
	if s == nil {
		return linkDesktopAddUserPagePending("addUser LoadType state")
	}
	if p.UserID == nil {
		return linkDesktopAddUserPagePending("BasePage.UserID")
	}
	user, err := p.UserID()
	if err != nil {
		return err
	}
	sql := append(legacy.TextFromString("select b.classid,b.classname,Cast(b.classid as nvarchar(32))+'_'+b.classname as link from [systype] a,[class] b where a.typeid=b.typeid and b.userid='"), user...)
	sql = append(sql, legacy.TextFromString("' and (a.typepath='link/index.asp' or a.typepath='link/index.aspx') order by b.rank asc")...)
	if p.NewBLL == nil {
		return linkDesktopAddUserPagePending("sys_wap_all_type_BLL constructor")
	}
	bll, err := p.NewBLL(cloneLinkDesktopAddUserSaveText(s.InstanceName))
	if err != nil {
		return err
	}
	if linkDesktopAddUserSaveNullObject(bll) {
		return linkDesktopAddUserPagePending("type BLL constructor returned no object")
	}
	if p.GetListBySQL == nil {
		return linkDesktopAddUserPagePending("sys_wap_all_type_BLL.GetListBySQL")
	}
	data, err := p.GetListBySQL(bll, sql)
	if err != nil {
		return err
	}
	table := func() (any, error) {
		tables, err := linkDesktopAddUserPageGet(data, p.Tables, "DataSet.Tables")
		if err != nil {
			return nil, err
		}
		if linkDesktopAddUserSaveNullObject(tables) {
			return nil, linkDesktopAddUserSaveNull("DataTableCollection.Item")
		}
		if p.TableAt == nil {
			return nil, linkDesktopAddUserPagePending("DataTableCollection.Item")
		}
		return p.TableAt(tables, 0)
	}
	firstTable, err := table()
	if err != nil {
		return err
	}
	rows, err := linkDesktopAddUserPageGet(firstTable, p.Rows, "DataTable.Rows")
	if err != nil {
		return err
	}
	if linkDesktopAddUserSaveNullObject(rows) {
		return linkDesktopAddUserSaveNull("DataRowCollection.Count")
	}
	if p.RowCount == nil {
		return linkDesktopAddUserPagePending("DataRowCollection.Count")
	}
	count, err := p.RowCount(rows)
	if err != nil {
		return err
	}
	if count <= 0 {
		if err := linkDesktopAddUserPageInsert(p.Controls, legacy.TextFromString("\u8fd8\u6ca1\u6709\u6211\u7684\u680f\u76ee")); err != nil {
			return err
		}
		dropdown, err := linkDesktopAddUserPageObject(p.Controls.Dropdown, "ddl_type")
		if err != nil {
			return err
		}
		if linkDesktopAddUserSaveNullObject(dropdown) {
			return linkDesktopAddUserSaveNull("DropDownList.SelectedIndex")
		}
		if p.Controls.SetSelectedIndex == nil {
			return linkDesktopAddUserPagePending("DropDownList.SelectedIndex")
		}
		return p.Controls.SetSelectedIndex(dropdown, 0)
	}
	// Every setter captures a fresh control before evaluating its fresh RHS.
	dropdown, err := linkDesktopAddUserPageObject(p.Controls.Dropdown, "ddl_type")
	if err != nil {
		return err
	}
	source, err := table()
	if err != nil {
		return err
	}
	if linkDesktopAddUserSaveNullObject(dropdown) {
		return linkDesktopAddUserSaveNull("DropDownList.DataSource")
	}
	if p.Controls.SetDataSource == nil {
		return linkDesktopAddUserPagePending("DropDownList.DataSource")
	}
	if err := p.Controls.SetDataSource(dropdown, source); err != nil {
		return err
	}
	columnName := func(name string) (legacy.Text, error) {
		t, err := table()
		if err != nil {
			return nil, err
		}
		columns, err := linkDesktopAddUserPageGet(t, p.Columns, "DataTable.Columns")
		if err != nil {
			return nil, err
		}
		if linkDesktopAddUserSaveNullObject(columns) {
			return nil, linkDesktopAddUserSaveNull("DataColumnCollection.Item")
		}
		if p.ColumnAt == nil {
			return nil, linkDesktopAddUserPagePending("DataColumnCollection.Item")
		}
		column, err := p.ColumnAt(columns, legacy.TextFromString(name))
		if err != nil {
			return nil, err
		}
		if linkDesktopAddUserSaveNullObject(column) {
			return nil, linkDesktopAddUserSaveNull("DataColumn.ToString")
		}
		if p.ColumnToString == nil {
			return nil, linkDesktopAddUserPagePending("DataColumn.ToString")
		}
		return p.ColumnToString(column)
	}
	for _, field := range []struct {
		name, stage string
		set         func(any, legacy.Text) error
	}{{"link", "DropDownList.DataTextField", p.Controls.SetDataTextField}, {"classid", "DropDownList.DataValueField", p.Controls.SetDataValueField}} {
		dropdown, err := linkDesktopAddUserPageObject(p.Controls.Dropdown, "ddl_type")
		if err != nil {
			return err
		}
		name, err := columnName(field.name)
		if err != nil {
			return err
		}
		if err := linkDesktopAddUserPageSetText(dropdown, field.set, name, field.stage); err != nil {
			return err
		}
	}
	dropdown, err = linkDesktopAddUserPageObject(p.Controls.Dropdown, "ddl_type")
	if err != nil {
		return err
	}
	if linkDesktopAddUserSaveNullObject(dropdown) {
		return linkDesktopAddUserSaveNull("DropDownList.DataBind")
	}
	if p.Controls.DataBind == nil {
		return linkDesktopAddUserPagePending("DropDownList.DataBind")
	}
	return p.Controls.DataBind(dropdown)
}

func loadLinkDesktopAddUserExistingBody(s *LinkDesktopAddUserPageState, p LinkDesktopAddUserExistingSteps) (legacy.Text, error) {
	if p.NewBLL == nil {
		return nil, linkDesktopAddUserPagePending("wap_link_BLL constructor")
	}
	bll, err := p.NewBLL(cloneLinkDesktopAddUserSaveText(s.InstanceName))
	if err != nil {
		return nil, err
	}
	if linkDesktopAddUserSaveNullObject(bll) {
		return nil, linkDesktopAddUserPagePending("link BLL constructor returned no object")
	}
	book, err := readLinkDesktopAddUserPageStatic(s, p.Static, false)
	if err != nil {
		return nil, err
	}
	if textEqual(book, "") {
		return legacy.Text{}, nil
	}
	savedBLL := bll
	book, err = readLinkDesktopAddUserPageStatic(s, p.Static, false)
	if err != nil {
		return nil, err
	}
	if p.ConvertToInt64 == nil {
		return nil, linkDesktopAddUserPagePending("Convert.ToInt64(string)")
	}
	id, err := p.ConvertToInt64(book)
	if err != nil {
		return nil, err
	}
	if p.GetModel == nil {
		return nil, linkDesktopAddUserPagePending("wap_link_BLL.GetModel")
	}
	model, err := p.GetModel(savedBLL, id)
	if err != nil {
		return nil, err
	}
	if linkDesktopAddUserSaveNullObject(model) {
		book, err := readLinkDesktopAddUserPageStatic(s, p.Static, false)
		if err != nil {
			return nil, err
		}
		message := append(legacy.TextFromString("\u83b7\u53d6\u4e0d\u5230\u884c\u6807\u8bc6\u4e3a"), book...)
		return append(message, legacy.TextFromString("\u7684\u6570\u636e!")...), nil
	}
	setControl := func(get func() (any, error), name, property string) error {
		target, err := linkDesktopAddUserPageObject(get, name)
		if err != nil {
			return err
		}
		if p.GetModelText == nil {
			return linkDesktopAddUserPagePending("wap_link_Model.get_" + property)
		}
		value, err := p.GetModelText(model, property)
		if err != nil {
			return err
		}
		return linkDesktopAddUserPageSetText(target, p.Controls.SetText, value, name+".Text")
	}
	if err := setControl(p.Controls.Title, "tb_title", "book_title"); err != nil {
		return nil, err
	}
	if err := setControl(p.Controls.URL, "tb_pub", "book_pub"); err != nil {
		return nil, err
	}
	dropdown, err := linkDesktopAddUserPageObject(p.Controls.Dropdown, "ddl_type")
	if err != nil {
		return nil, err
	}
	items, err := linkDesktopAddUserPageGet(dropdown, p.Controls.Items, "ddl_type.Items")
	if err != nil {
		return nil, err
	}
	if linkDesktopAddUserSaveNullObject(items) {
		return nil, linkDesktopAddUserSaveNull("ListItemCollection.Count")
	}
	if p.Controls.ItemCount == nil {
		return nil, linkDesktopAddUserPagePending("ListItemCollection.Count")
	}
	count, err := p.Controls.ItemCount(items)
	if err != nil {
		return nil, err
	}
	classValue := func() (legacy.Text, error) {
		if p.GetModelInt64 == nil {
			return nil, linkDesktopAddUserPagePending("wap_link_Model.get_book_classid")
		}
		class, err := p.GetModelInt64(model, "book_classid")
		if err != nil {
			return nil, err
		}
		if p.Int64ToString == nil {
			return nil, linkDesktopAddUserPagePending("Int64.ToString current culture")
		}
		value, err := p.Int64ToString(class)
		return cloneLinkDesktopAddUserSaveText(value), err
	}
	selectValue := false
	if count > 0 {
		value, err := classValue()
		if err != nil {
			return nil, err
		}
		selectValue = !textEqual(value, "")
	}
	if selectValue {
		dropdown, err := linkDesktopAddUserPageObject(p.Controls.Dropdown, "ddl_type")
		if err != nil {
			return nil, err
		}
		value, err := classValue()
		if err != nil {
			return nil, err
		}
		if err := linkDesktopAddUserPageSetText(dropdown, p.Controls.SetSelectedValue, value, "DropDownList.SelectedValue"); err != nil {
			return nil, err
		}
	} else {
		if err := linkDesktopAddUserPageInsert(p.Controls, legacy.TextFromString("\u8bf7\u9009\u62e9")); err != nil {
			return nil, err
		}
	}
	if err := setControl(p.Controls.Editor, "FreeTextBox1", "book_content"); err != nil {
		return nil, err
	}
	return legacy.Text{}, nil
}

// b() catches only an explicitly adapted native System.Exception. Its result
// is not a MessageBox call and is discarded by the original Page_Load.
func LoadLinkDesktopAddUserExisting(s *LinkDesktopAddUserPageState, p LinkDesktopAddUserExistingSteps) (legacy.Text, error) {
	if s == nil {
		return nil, linkDesktopAddUserPagePending("addUser existing state")
	}
	value, err := loadLinkDesktopAddUserExistingBody(s, p)
	if err != nil && !errors.Is(err, ErrLinkDesktopAddUserPagePending) && linkDesktopAddUserSaveCaught(err) {
		return linkDesktopAddUserExceptionMessage(err, LinkDesktopAddUserSaveSteps{ExceptionMessage: p.ExceptionMessage})
	}
	return value, err
}
