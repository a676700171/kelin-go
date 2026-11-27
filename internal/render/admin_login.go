package render

import "strings"

// AdminLogin reproduces the original Admin/Login.aspx static render block.
// The source page only varies the link back to the root site through pd.
func AdminLogin(pd bool) string {
	body := adminLoginTemplate
	link := `<a href="/index.aspx">返回总站首页</a> `
	if pd {
		link = ""
	}
	body = strings.Replace(body, "{{ROOT_LINK}}", link, 1)
	return strings.ReplaceAll(body, "\n", "\r\n")
}

// Captured from reference/legacy/Admin/Login.aspx (CP936 source SHA256
// FF7BF350F28BB28AC0972E626E365FD740A59A7B4AE04C9397D2F46274F49A00).
const adminLoginTemplate = `<html xmlns="http://www.w3.org/1999/xhtml">
<head>
<meta http-equiv="Content-Type" content="text/html; charset=gb2312" />
<title>登陆</title>
<link href="../NetCSS/style.css" rel="stylesheet" type="text/css">
<script language="javascript" type="text/javascript">
    document.onkeydown = function() {
        var k = window.event.keyCode;
        if (k == "13") {
            Login.submit();
        }
    }
 </script>   
</head>
<body topmargin="0" bgcolor="#FFFFFF">    
 
                <form name="Login" action="Login.aspx" method="post">  
                <input type="hidden"name="ActionStatus" value="login" />

                    <table  cellspacing="1" cellpadding="3" width="220" align="center" border="0" bgcolor="#99ccff">
                       
                            <tr>
                                <td colspan="2" height="22">
                                    <img height="11" src="../NetImages/shdot.gif" width="11" border="0">
                                                                <b>站长登录</b>
                                </td>
                            </tr>
                            <tr bgcolor="#f6f6f6">
                                <td  width="69" bgcolor="#f6f6f6">
                               
                                        <b>&nbsp; 用户名：</b>
                                </td>
                                <td width="137" bgcolor="#f6f6f6">
                                    &nbsp;<input onfocus="this.select()" name="UserName" style="width:120" value="" />
                                        　</td>
                            </tr>
                            <tr>
                                <td  width="69" bgcolor="#ffffff" height="24">
                                    <b>&nbsp; 密码：</b>
                                </td>
                                <td width="137" bgcolor="#ffffff" height="24">
                                    &nbsp;<input onfocus="this.select()" type="password" name="Password" style="width:120" value="" /></td>
                            </tr>
                            <tr bgcolor="#f6f6f6">
                                <td  width="69" bgcolor="#f6f6f6">
                                   
                                        <b>&nbsp; 验证码：</b>
                                </td>
                                <td width="137" bgcolor="#f6f6f6">
                                 &nbsp;<input onfocus="this.select()" size="4" name="CheckCode" value=""/> <img src="CreatImage.aspx" />                                   
                                </td>
                            </tr>
                            <tr align="center" bgcolor="#FFFFFF">
                                <td bgcolor="#FFFFFF" colspan="2" height="26">
                                                                    
                                  <input type="submit" name="bt" value="登录" class="bt" />
                                  <input type="button" onclick="window.open('sendMail.aspx', 'getmail', 'height=200, width=430, toolbar= no, menubar=no, scrollbars=no, resizable=no, location=no, status=no');" name="g" value="忘记密码" class="bt" />
                                                                        
                                                                 
                                	
                                </td>
                            </tr>
                                                  
                    </table>
                    </form>
               
    			<p align="center">
               
    <br/>
    <br/>
    
    {{ROOT_LINK}}
    
    
    技术支持:<a href="http://kelink.com">kelink.com</a></p>

</body>
</html>`
