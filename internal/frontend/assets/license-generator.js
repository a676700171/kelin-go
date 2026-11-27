"use strict";

function updatePasswordHint(selectElement) {
  var passwordInput = document.getElementById("txtAuthPassword");
  var passwordHint = document.getElementById("passwordHint");
  if (!passwordInput || !passwordHint || !selectElement) return;
  if (selectElement.value === "3") {
    passwordInput.placeholder = "\u8bf7\u8f93\u5165DIV\u7248\u6388\u6743\u5bc6\u7801";
    passwordHint.innerText = "\u63d0\u793a\uff1a\u6b64\u5bc6\u7801\u4e3aDIV\u7248\u4e13\u5c5e\u5bc6\u7801";
  } else {
    passwordInput.placeholder = "\u8bf7\u8f93\u5165\u9ad8\u7ea7\u7248\u672c\uff08\u4f01\u4e1a/\u6807\u51c6/\u6e90\u7801\u7248\uff09\u6388\u6743\u5bc6\u7801";
    passwordHint.innerText = "\u63d0\u793a\uff1a\u6b64\u5bc6\u7801\u9002\u7528\u4e8e\u4f01\u4e1a\u7248\u3001\u6807\u51c6\u7248\u3001\u6e90\u7801\u7248";
  }
}

window.onload = function () {
  updatePasswordHint(document.getElementById("ddlVersion"));
};

function copyLicense() {
  var hiddenField = document.getElementById("hfGeneratedLicense");
  var textarea = document.getElementById("generatedLicense");
  var license = "";
  if (hiddenField && hiddenField.value) license = hiddenField.value;
  else if (textarea && textarea.value) license = textarea.value;
  if (!license) {
    alert("\u65e0\u6388\u6743\u7801\u53ef\u590d\u5236");
    return;
  }
  var tempTextarea = document.createElement("textarea");
  tempTextarea.value = license;
  document.body.appendChild(tempTextarea);
  tempTextarea.select();
  try {
    document.execCommand("copy");
    alert("\u6388\u6743\u7801\u5df2\u590d\u5236\u5230\u526a\u8d34\u677f");
  } catch (err) {
    alert("\u590d\u5236\u5931\u8d25\uff0c\u8bf7\u624b\u52a8\u590d\u5236");
  } finally {
    document.body.removeChild(tempTextarea);
  }
}
