package httpapp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"kelin-go/internal/auth"
)

type nativeReplyDeleteFileTestAuthority struct { checks,fail int }
func (*nativeReplyDeleteFileTestAuthority) AuthorizeNativeAdminForumRepliesBatch(context.Context,auth.NativeAdminForumRepliesRequest)(auth.NativeAdminForumRepliesAdmission,error){return auth.NativeAdminForumRepliesAdmission{},auth.ErrNativeAdminForumRepliesDenied}
func (*nativeReplyDeleteFileTestAuthority) AuthorizeNativeAdminForumRepliesItem(context.Context,int,int64)(auth.NativeAdminForumRepliesAdmission,error){return auth.NativeAdminForumRepliesAdmission{},auth.ErrNativeAdminForumRepliesDenied}
func (a *nativeReplyDeleteFileTestAuthority) RevalidateNativeAdminForumReplies(context.Context,auth.NativeAdminForumRepliesAdmission)error{a.checks++;if a.fail>0&&a.checks==a.fail{return auth.ErrNativeAdminForumRepliesDenied};return nil}

func nativeReplyDeleteFileTestOwner(t *testing.T)(*NativeAdminForumRepliesDeleteFileOwner,string){
	t.Helper()
	old,dir := forumDeleteFilesTestOwner(t,"exe")
	f,err := NewNativeAdminForumRepliesDeleteFileOwner(old.root,old.settings,old.matching);if err!=nil{t.Fatal(err)}
	return f,dir
}
func nativeReplyDeleteFileTestAdmission(role string)auth.NativeAdminForumRepliesAdmission{return auth.NativeAdminForumRepliesAdmission{SiteID:1000,ActorSiteID:1000,ActorID:1000,OwnerID:1000,Role:role,IsCheckSite:"1",Index:0,ReplyID:9,Command:"del"}}
func nativeReplyDeleteTestPut(t *testing.T,dir,name string){t.Helper();p:=filepath.Join(dir,filepath.FromSlash(name));if err:=os.MkdirAll(filepath.Dir(p),0700);err!=nil{t.Fatal(err)};if err:=os.WriteFile(p,[]byte("fixture"),0600);err!=nil{t.Fatal(err)}}

func TestNativeReplyDeleteFilesNon00ExtensionStopsBeforeDatabaseContract(t *testing.T){
	for _,role:=range []string{"01","03","04"}{
		owner,dir:=nativeReplyDeleteFileTestOwner(t)
		for _,name:=range []string{"UploadFiles/1000/first.jpg","UploadFiles/1000/block.exe","UploadFiles/1000/later.jpg"}{nativeReplyDeleteTestPut(t,dir,name)}
		r,err:=owner.DeleteNativeAdminForumReplyFiles(context.Background(),nativeReplyDeleteFileTestAdmission(role),[]string{"/UploadFiles/1000/first.jpg","/UploadFiles/1000/block.exe","/UploadFiles/1000/later.jpg"},&nativeReplyDeleteFileTestAuthority{})
		if !errors.Is(err,ErrNativeAdminForumReplyFileExtension)||r.Confirmed||!r.StoppedByExtension||!r.Attempted||r.Deleted!=1{t.Fatal(role,r,err)}
		if _,err:=os.Stat(filepath.Join(dir,"UploadFiles","1000","later.jpg"));err!=nil{t.Fatal("later file deleted",err)}
	}
}

func TestNativeReplyDeleteFiles00ExtensionReturnsConfirmedForOriginalDBContinuation(t *testing.T){
	owner,dir:=nativeReplyDeleteFileTestOwner(t)
	for _,name:=range []string{"bbs/first.jpg","bbs/block.exe","bbs/later.jpg"}{nativeReplyDeleteTestPut(t,dir,name)}
	r,err:=owner.DeleteNativeAdminForumReplyFiles(context.Background(),nativeReplyDeleteFileTestAdmission("00"),[]string{"first.jpg|block.exe|later.jpg"},&nativeReplyDeleteFileTestAuthority{})
	if err!=nil||!r.Confirmed||!r.StoppedByExtension||r.Deleted!=1{t.Fatal(r,err)}
	if _,err:=os.Stat(filepath.Join(dir,"bbs","later.jpg"));err!=nil{t.Fatal("embedded ordered split lost stop",err)}
}

func TestNativeReplyDeleteFilesNon00ForeignSiteStopsLoopButAllowsDBContinuation(t *testing.T){
	owner,dir:=nativeReplyDeleteFileTestOwner(t)
	for _,name:=range []string{"UploadFiles/1000/first.jpg","UploadFiles/2000/foreign.jpg","UploadFiles/1000/later.jpg"}{nativeReplyDeleteTestPut(t,dir,name)}
	r,err:=owner.DeleteNativeAdminForumReplyFiles(context.Background(),nativeReplyDeleteFileTestAdmission("04"),[]string{"/UploadFiles/1000/first.jpg","/UploadFiles/2000/foreign.jpg","/UploadFiles/1000/later.jpg"},&nativeReplyDeleteFileTestAuthority{})
	if err!=nil||!r.Confirmed||r.StoppedByExtension||r.Deleted!=1{t.Fatal(r,err)}
	for _,name:=range []string{"UploadFiles/2000/foreign.jpg","UploadFiles/1000/later.jpg"}{if _,err:=os.Stat(filepath.Join(dir,filepath.FromSlash(name)));err!=nil{t.Fatal("site stop bypassed",name,err)}}
}

func TestNativeReplyDeleteFilesChangedAuthorityPreservesEarlierDeletionReceipt(t *testing.T){
	owner,dir:=nativeReplyDeleteFileTestOwner(t)
	for _,name:=range []string{"bbs/first.jpg","bbs/later.jpg"}{nativeReplyDeleteTestPut(t,dir,name)}
	r,err:=owner.DeleteNativeAdminForumReplyFiles(context.Background(),nativeReplyDeleteFileTestAdmission("00"),[]string{"first.jpg","later.jpg"},&nativeReplyDeleteFileTestAuthority{fail:3})
	if !errors.Is(err,auth.ErrNativeAdminForumRepliesDenied)||r.Confirmed||!r.Attempted||r.Deleted!=1{t.Fatal(r,err)}
	if _,err:=os.Stat(filepath.Join(dir,"bbs","first.jpg"));!os.IsNotExist(err){t.Fatal("earlier effect rolled back",err)}
	if _,err:=os.Stat(filepath.Join(dir,"bbs","later.jpg"));err!=nil{t.Fatal("authority failure continued",err)}
}

func TestNativeReplyDeleteFilesNoRole00ForgeryMissingAndRemoteSkips(t *testing.T){
	owner,_:=nativeReplyDeleteFileTestOwner(t)
	a:=nativeReplyDeleteFileTestAdmission("02")
	if _,err:=owner.DeleteNativeAdminForumReplyFiles(context.Background(),a,nil,&nativeReplyDeleteFileTestAuthority{});!errors.Is(err,auth.ErrNativeAdminForumRepliesDenied){t.Fatal(err)}
	a.Role="03"
	r,err:=owner.DeleteNativeAdminForumReplyFiles(context.Background(),a,[]string{"        ","missing.jpg","http://remote/file.jpg",".jpg"},&nativeReplyDeleteFileTestAuthority{})
	if err!=nil||!r.Confirmed||r.Attempted||r.Deleted!=0{t.Fatal(r,err)}
}
