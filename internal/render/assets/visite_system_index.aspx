<%@ Page Language="C#" AutoEventWireup="true" Codebehind="systemindex.aspx.cs" Inherits="KeLin.WebSite.visiteCount.systemindex" %>

<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd">
<html xmlns="http://www.w3.org/1999/xhtml">
<head runat="server">
    <title>总系统统计</title>
<meta http-equiv="Content-Type" content="text/html; charset=gb2312" />
<link href="/NetCSS/style.css" rel="stylesheet" type="text/css">
</head>
<body>
    <form id="form1" runat="server">
        <table cellspacing="0" cellpadding="0" width="100%" border="0">
            <tbody>
                <tr>
                    <td colspan="4">
                        <table width="100%" border="0" cellpadding="0" cellspacing="0">
                            <tr>
                                <td width="1%"><img src="/NetImages/main_title_01.gif" width="12" height="24"></td>
                                <td width="98%" background="/NetImages/main_title_02.gif">
                                    <table width="100%" border="0" align="center" cellpadding="0" cellspacing="0">
                                        <tr>
                                            <td width="2%"><div align="center"><img src="/NetImages/i08.gif" width="16" height="16"></div></td>
                                            <td width="98%" height="24" valign="middle">系统管理 &gt;&gt; 公告信息 &gt;&gt; 总系统统计</td>
                                        </tr>
                                    </table>
                                </td>
                                <td width="1%"><img src="/NetImages/main_title_03.gif" width="13" height="24"></td>
                            </tr>
                        </table>
                    </td>
                </tr>
                <tr>
                    <td valign="top" align="left">
                        <div class="txt4">
                        <table height="100%" cellspacing="0" cellpadding="0" width="100%" border="0" class="TABLE6">
                            <tbody>
                                <tr>
                                    <td valign="top" style="width: 100%;">
                                        <table cellspacing="7" width="100%">
                                            <tbody>
                                                <tr>
                                                    <td>
                                                        <table class="tableBorder" cellspacing="1" cellpadding="3" width="100%">
                                                            <tbody>
                                                                <tr><td class="column" colspan="2"><font face="宋体">总系统统计(所有网站访问之和) </font></td></tr>
                                                                <tr><td width="16%" class="f" style="width: 16%"><font face="宋体">总访问量： </font></td><td width="31%" class="fh3"><asp:Label ID="vtotal" runat="server" Text="Label"></asp:Label></td></tr>
                                                                <tr><td width="16%" class="f" style="width: 16%"><font face="宋体">IP总访问量： </font></td><td width="31%" class="fh3"><asp:Label ID="vtotal1" runat="server" Text="Label"></asp:Label></td></tr>
                                                                <tr><td class="f" style="width: 16%"><font face="宋体">今年访问量： </font></td><td class="fh3"><asp:Label ID="vnowyear" runat="server" Text="Label"></asp:Label>&nbsp;</td></tr>
                                                                <tr><td class="f" style="width: 16%"><font face="宋体">今月访问量：</font></td><td class="fh3"><asp:Label ID="vnowmonth" runat="server" Text="Label"></asp:Label></td></tr>
                                                                <tr><td class="f" style="width: 16%"><font face="宋体">上月访问量： </font></td><td class="fh3"><asp:Label ID="vpremonth" runat="server" Text="Label"></asp:Label></td></tr>
                                                                <tr><td class="f" style="width: 16%"><font face="宋体">今周访问量： </font></td><td class="fh3"><asp:Label ID="vweek" runat="server" Text="Label"></asp:Label></td></tr>
                                                                <tr><td class="f" style="width: 16%"><font face="宋体">今日访问量： </font></td><td class="fh3"><asp:Label ID="vtoday" runat="server" Text="Label"></asp:Label></td></tr>
                                                                <tr><td class="f" style="width: 16%">昨日访问量：</td><td class="fh3"><asp:Label ID="vyestaday" runat="server" Text="Label"></asp:Label></td></tr>
                                                                <tr><td class="f" style="width: 16%">平均日访问量：</td><td class="fh3"><asp:Label ID="vavercount" runat="server" Text="Label"></asp:Label></td></tr>
                                                                <tr><td class="f" style="width: 16%">当前在线人数：</td><td class="fh3"><asp:Label ID="fonline" runat="server" Text="Label" Font-Bold="False" ForeColor="Black"></asp:Label></td></tr>
                                                                <tr><td class="f" style="width: 16%">用本系统前：</td><td class="fh3"><asp:Label ID="startcount" runat="server" Text="Label" Font-Bold="False" ForeColor="Black"></asp:Label></td></tr>
                                                                <tr><td class="f" style="width: 16%">用本系统后：</td><td class="fh3"><asp:Label ID="vtotal2" runat="server" Text="Label" Font-Bold="False" ForeColor="Black"></asp:Label></td></tr>
                                                                <tr><td class="f" style="width: 16%">开始统计时间：</td><td class="fh3"><asp:Label ID="vstarttime" runat="server" Font-Bold="False" ForeColor="Black" Text="Label"></asp:Label></td></tr>
                                                                <tr><td class="f" style="width: 16%">总共统计天数：</td><td class="fh3"><asp:Label ID="vdatecount" runat="server" Text="Label" Font-Bold="False" ForeColor="Black"></asp:Label></td></tr>
                                                                <tr><td class="f" style="width: 16%">预计今日访问量：</td><td class="fh3"><asp:Label ID="vguesstoday" runat="server" Text="Label" Font-Bold="False" ForeColor="Black"></asp:Label></td></tr>
                                                            </tbody>
                                                        </table>
                                                    </td>
                                                </tr>
                                            </tbody>
                                        </table>
                                        <table width="100%"><tr><td colspan="2" align="center"><br /><br /><br /></td></tr></table>
                                    </td>
                                </tr>
                            </tbody>
                        </table>
                        </div>
                    </td>
                </tr>
                <tr><td align="right"></td></tr>
                <tr><td align="center">页面执行时间：<%=loadpagetime %>&nbsp;毫秒！</td></tr>
            </tbody>
        </table>
    </form>
</body>
</html>
