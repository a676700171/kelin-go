package render

func AdminIndex(title, managerLevel string) string {
	mainFrame := `/visiteCount/CountTree.aspx`
	if managerLevel == "03" {
		mainFrame = `ContentTreeSel.aspx`
	} else if managerLevel == "04" {
		mainFrame = `/bbs/index.aspx?action=webAdmin`
	}
	return "\r\n<!DOCTYPE HTML PUBLIC \"-//W3C//DTD HTML 4.01 Frameset//EN\" \"http://www.w3.org/TR/html4/frameset.dtd\">\r\n" +
		"<html>\r\n<head runat=\"server\">\r\n<meta http-equiv=\"Content-Type\" content=\"text/html; charset=gb2312\">\r\n<title>" + title + "</title>\r\n</head>\r\n" +
		"<frameset rows=\"70,*\" cols=\"*\" frameborder=\"NO\" border=\"0\" framespacing=\"0\">\r\n" +
		"  <frame src=\"top.aspx\" name=\"top\" scrolling=\"NO\" noresize >\r\n" +
		"  <frameset cols=\"145,10,*\" framespacing=\"0\" frameborder=\"no\" border=\"0\" name=\"forum\">\r\n" +
		"    <frame src=\"left.aspx\" name=\"left\" scrolling=\"auto\" noresize>\r\n" +
		"    <frame src=\"mid.aspx\" name=\"mid\" scrolling=\"NO\" noresize>\r\n    \r\n" +
		"    <frame src=\"" + mainFrame + "\" name=\"main\" frameborder=\"no\" scrolling=\"yes\">\r\n" +
		"    \r\n  </frameset>\r\n</frameset>\r\n<noframes><body>\r\n</body></noframes>\r\n</html>\r\n"
}
