package repository

import (
	"context"
	"database/sql"
	"slices"
	"strconv"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// This delta depends on the sealed site-info candidates and existing package
// test helpers. It must fail before nullable-default-parity.patch is applied.
func TestNativeAdminSiteInfoNullableDefaultProjectionDoesNotChangeRawWitness(t *testing.T) {
	for _,layout:=range []bool{false,true} {
		t.Run(strconv.FormatBool(layout),func(t *testing.T){
			r,mock:=nativeSiteInfoTestRepository(t)
			owner:=nativeSiteInfoTestOwner(t,layout)
			column:=slices.Index(owner.columns,"MaxPerPage_Default")
			if column<0 {t.Fatal("missing known nullable default column")}
			owner.cells[column]=sql.NullString{}
			before:=slices.Clone(owner.cells)
			revision:=nativeSiteInfoRevision(1000,owner)
			expectNativeDefaultsDirectGuard(t,mock,layout)
			expectNativeSiteInfoTestRead(mock,owner)
			view,err:=r.Read(context.Background(),1000)
			if err!=nil || view.Fields[2]!="0" || view.Revision!=revision || !slices.Equal(before,owner.cells) {t.Fatal("nullable default display changed raw owner witness",err,view.Fields[2])}
			input:=nativeSiteInfoTestInput(t,r,owner)
			fields,err:=NativeAdminSiteInfoExpectedFields(1000,input)
			if err!=nil || fields[2]!="0" || owner.cells[column].Valid {t.Fatal("projected zero could not round-trip or mutated raw NULL",err)}
		})
	}
}

func TestNativeAdminSiteInfoNullableDefaultSubmitSavedVersusAlreadyZero(t *testing.T) {
	for _,wasNull:=range []bool{false,true} {
		t.Run(strconv.FormatBool(wasNull),func(t *testing.T){
			r,mock:=nativeSiteInfoTestRepository(t)
			conn,ctx,columns:=nativeSiteInfoTestDetachedLease(t,r,mock,true)
			owner:=nativeSiteInfoTestOwner(t,true)
			column:=slices.Index(columns,"MaxPerPage_Default")
			if column<0 {t.Fatal("missing known nullable default column")}
			owner.cells[column]=sql.NullString{String:"0",Valid:true}
			if wasNull {owner.cells[column]=sql.NullString{}}
			before:=slices.Clone(owner.cells)
			revision:=nativeSiteInfoRevision(1000,owner)
			input:=nativeSiteInfoTestInput(t,r,owner)
			if input.Fields[2].String()!="0" {t.Fatal("required field was left blank")}
			plan:=nativeSiteInfoTestPlan(t,input)
			expectNativeSiteInfoTestRead(mock,owner)
			if wasNull {
				expectNativeDefaultsDirectGuard(t,mock,true)
				write,fresh:=expectNativeSiteInfoTestWrite(t,mock,owner,plan)
				for i,cell:=range fresh.cells {
					if i==column {if !cell.Valid || cell.String!="0" {t.Fatal("NULL default did not target numeric zero")};continue}
					if cell!=before[i] {t.Fatal("nullable-default delta changed another raw cell",columns[i])}
				}
				write.WillReturnResult(sqlmock.NewResult(0,1))
				expectNativeSiteInfoTestRead(mock,fresh)
			}
			result,err:=r.saveOnLease(ctx,conn,columns,1000,revision,plan)
			want:=NativeAdminSiteInfoUnchanged
			if wasNull {want=NativeAdminSiteInfoSaved}
			if err!=nil || result.State!=want || result.WriteAttempted!=wasNull || result.Site.Fields[2]!="0" || !slices.Equal(before,owner.cells) {t.Fatal("nullable default save state/ownership changed",err,result.State)}
			if (result.Site.Revision!=revision)!=wasNull {t.Fatal("raw NULL-to-zero revision not distinguished from existing zero")}
		})
	}
}
