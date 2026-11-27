package repository

import (
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPSigninAdminWriteIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("three-original-assignment-groups", func(t *testing.T) {
		for _, c := range []struct {
			source, query string
			args          []any
		}{
			{"update [wap_qiandao_config] set Sitename='name',face='a_1.gif',Greetings='hello',DLLKEY = 'posted' where siteid=1000", "UPDATE `wap_qiandao_config` SET `Sitename`=?,`face`=?,`Greetings`=?,`DLLKEY`=? WHERE `siteid`=CAST(? AS DECIMAL(38,0))", []any{"name", "a_1.gif", "hello", "posted", "1000"}},
			{"update [wap_qiandao_config] set coin=11,experience=22,CoinIncrease='1.50',ExperienceIncrease = 'bad',ALLCoinIncrease=3,FirstSigninCoin=4,FirstSigninExperience=5,ALLFirstSigninCoin=6,ALLFirstSigninExperience=7 where siteid=1000", "UPDATE `wap_qiandao_config` SET `coin`=CAST(? AS DECIMAL(38,0)),`experience`=CAST(? AS DECIMAL(38,0)),`CoinIncrease`=?,`ExperienceIncrease`=?,`ALLCoinIncrease`=CAST(? AS DECIMAL(38,0)),`FirstSigninCoin`=CAST(? AS DECIMAL(38,0)),`FirstSigninExperience`=CAST(? AS DECIMAL(38,0)),`ALLFirstSigninCoin`=CAST(? AS DECIMAL(38,0)),`ALLFirstSigninExperience`=CAST(? AS DECIMAL(38,0)) WHERE `siteid`=CAST(? AS DECIMAL(38,0))", []any{"11", "22", "1.50", "bad", "3", "4", "5", "6", "7", "1000"}},
			{"update [wap_qiandao_config] set SigninCap=88,SigninFloor=2,NewSigninTop=9,StarSigninTop = 10 where siteid=1000", "UPDATE `wap_qiandao_config` SET `SigninCap`=CAST(? AS DECIMAL(38,0)),`SigninFloor`=CAST(? AS DECIMAL(38,0)),`NewSigninTop`=CAST(? AS DECIMAL(38,0)),`StarSigninTop`=CAST(? AS DECIMAL(38,0)) WHERE `siteid`=CAST(? AS DECIMAL(38,0))", []any{"88", "2", "9", "10", "1000"}},
		} {
			p, err := planWAPSigninAdminWrite(x(c.source))
			if err != nil || p.insert || p.table != "wap_qiandao_config" || p.query != c.query || !reflect.DeepEqual(p.args, c.args) {
				t.Fatal(c.source, p, err)
			}
		}
	})
	t.Run("non-n-cp936-quote-and-no-default-key", func(t *testing.T) {
		p, err := planWAPSigninAdminWrite(x("update [wap_qiandao_config] set Sitename='\u4e2d\u6587\U0001f600',face='it''s',Greetings='hello',DLLKEY = 'not888' where siteid=1000"))
		if err != nil || !reflect.DeepEqual(p.args, []any{"\u4e2d\u6587??", "it's", "hello", "not888", "1000"}) {
			t.Fatal(p, err)
		}
	})
	t.Run("no-extra-columns-predicates-batches-or-n-literals", func(t *testing.T) {
		for _, source := range []string{
			"update [wap_qiandao_config] set Sitename='a',face='b',Greetings='c',DLLKEY='d' where siteid=1000 and ID=1",
			"update [wap_qiandao_config] set Sitename=N'a',face='b',Greetings='c',DLLKEY='d' where siteid=1000",
			"update [wap_qiandao_config] set face='b',Sitename='a',Greetings='c',DLLKEY='d' where siteid=1000",
			"update [wap_qiandao_config] set Sitename='a',face='b',Greetings='c',DLLKEY='d'; delete from user",
			"update [wap_qiandao_config] set SigninCap=1,SigninFloor=2,NewSigninTop=3,StarSigninTop=4,siteid=2000 where siteid=1000",
			"update [user] set Sitename='a',face='b',Greetings='c',DLLKEY='d' where siteid=1000",
		} {
			if p, err := planWAPSigninAdminWrite(x(source)); err == nil {
				t.Fatal("unwitnessed Admin SQL", source, p)
			}
		}
	})
	t.Run("integer-domain-no-range-policy-for-raw-settings", func(t *testing.T) {
		p, err := planWAPSigninAdminWrite(x("update [wap_qiandao_config] set SigninCap=-1,SigninFloor=0,NewSigninTop=9223372036854775807,StarSigninTop = -2 where siteid=1000"))
		if err != nil || !reflect.DeepEqual(p.args, []any{"-1", "0", "9223372036854775807", "-2", "1000"}) {
			t.Fatal(p, err)
		}
	})
}
