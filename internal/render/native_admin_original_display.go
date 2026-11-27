package render

// Keep original single-line controls compact without shrinking native row counts.
const nativeAdminOriginalDisplayStyles = `
.native-site-info,
.native-char-replace { min-width: 0; overflow-wrap: anywhere; }
.native-site-info input[type="text"],
.native-char-replace input[type="text"],
.native-site-info select,
.native-char-replace select,
.native-site-info input[type="submit"],
.native-char-replace input[type="submit"],
.native-site-info button,
.native-char-replace button {
  box-sizing: border-box;
  max-width: 100%;
  min-height: 32px;
  height: 32px;
  font: inherit;
}
.native-site-info input[type="text"],
.native-char-replace input[type="text"] {
  display: inline-block;
  width: auto;
  padding: 4px 6px;
}
.native-site-info select,
.native-char-replace select { width: auto; padding: 4px 6px; }
.native-site-info input[type="submit"],
.native-char-replace input[type="submit"],
.native-site-info button,
.native-char-replace button { padding: 0 8px; line-height: 30px; }
.native-site-info textarea,
.native-char-replace textarea {
  box-sizing: border-box;
  max-width: 100%;
  height: auto;
}
.native-site-info .content,
.native-char-replace .content,
.native-char-replace .line1,
.native-char-replace .line2 { overflow-wrap: anywhere; }
.native-site-info .error { color: #a31414; }
`
