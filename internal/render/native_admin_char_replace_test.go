package render

import (
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestNativeCharReplaceRendererBulkOriginalControls(t *testing.T){
	body:=NativeAdminCharReplace(AdminNativeCharReplacePage{Kind:"add",SiteID:"1000",Token:"token",Loaded:true,Num:2,BatchRows:[]int{1,2},ContextPage:3})
	for _,needle:=range []string{`name="g1"`,`name="gt"`,`method="get"`,`method="post"`,`name="num" value="2"`,`name="classid" value="0"`,`name="action" value="gomod"`,`name="csrf" value="token"`,`rows="5" style="width:100%"`}{if !strings.Contains(body,needle){t.Fatal("missing control",needle,body)}}
	if strings.Count(body,`textarea name="oldchar"`)!=2||strings.Count(body,`textarea name="newchar"`)!=2||strings.Contains(body,".aspx"){t.Fatal(body)}
}

func TestNativeCharReplaceRendererRawEscapingAndOrder(t *testing.T){
	record:=repository.NativeCharReplaceRecord{Rule:auth.NativeCharReplaceRule{ID:4,SiteID:1000,Old:legacy.TextFromString("&lt;<\"'"),New:legacy.TextFromString("&amp;"),ThreeTop:legacy.TextFromString(""),ThreeDown:legacy.TextFromString("")},Revision:strings.Repeat("a",64)}
	body:=NativeAdminCharReplace(AdminNativeCharReplacePage{Kind:"mod",Loaded:true,SiteID:"1000",Record:record})
	old,newValue:=strings.Index(body,`textarea name="oldchar"`),strings.Index(body,`textarea name="newchar"`)
	if old<0||newValue<=old||!strings.Contains(body,"&amp;lt;&lt;&#34;&#39;")||!strings.Contains(body,"&amp;amp;")||strings.Contains(body,"&lt;<"){t.Fatal(body)}
}

func TestNativeCharReplaceRendererPartialResultsNoRepeatForm(t *testing.T){
	body:=NativeAdminCharReplace(AdminNativeCharReplacePage{Kind:"add",Loaded:false,Error:"Unconfirmed; do not resubmit.",Results:[]NativeCharReplaceBulkResult{{Index:1,Saved:true},{Index:2,Required:true}}})
	if !strings.Contains(body,"NO.1 Success!")||!strings.Contains(body,"NO.2 Failure")||strings.Contains(body,`name="gt"`){t.Fatal(body)}
}

func TestNativeCharReplaceRendererDeleteIsPOSTAndNavigationScoped(t *testing.T){
	body:=NativeAdminCharReplace(AdminNativeCharReplacePage{Kind:"del",Loaded:true,Record:repository.NativeCharReplaceRecord{Rule:auth.NativeCharReplaceRule{ID:1},Revision:strings.Repeat("a",64)}})
	if !strings.Contains(body,`method="post"`)||!strings.Contains(body,`name="action" value="godel"`)||!strings.Contains(body,`name="revision"`)||strings.Contains(body,"?action=godel"){t.Fatal(body)}
	for _,value:=range []string{"https://other/admin/charreplace/list.html","//other/admin/charreplace/list.html","javascript:alert(1)","/admin/charreplace/list.aspx","/admin/charreplace/list.html?csrf=x","/admin/charreplace/list.html?action=godel"}{if NativeCharReplaceNavigationValid([]NativeCharReplaceLink{{URL:value}}){t.Fatal("unsafe link",value)}}
	if !NativeCharReplaceNavigationValid([]NativeCharReplaceLink{{URL:"/admin/charreplace/list.html?action=class&page=2&key=%3C"}}){t.Fatal("valid native paging rejected")}
}
