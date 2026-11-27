(function () {
  "use strict";
  var form = document.getElementById("form1");
  if (!form) return;
  var notice = form.querySelector("[data-editor-alert]");
  if (notice) {
    var message = notice.getAttribute("data-editor-alert");
    if (message) window.alert(message);
  }
  form.addEventListener("click", function (event) {
    var target = event.target;
    if (!target || typeof target.getAttribute !== "function") return;
    var popup = target.getAttribute("data-editor-popup");
    if (popup) {
      event.preventDefault();
      window.open(popup);
      return;
    }
    var date = target.getAttribute("data-editor-date");
    if (date && typeof window.WdatePicker === "function") {
      event.preventDefault();
      window.WdatePicker({ el: date });
    }
  });
  form.addEventListener("keydown", function (event) {
    var target = event.target;
    if (!target || typeof target.getAttribute !== "function") return;
    var date = target.getAttribute("data-editor-date");
    if (date && (event.key === "Enter" || event.key === " ") && typeof window.WdatePicker === "function") {
      event.preventDefault();
      window.WdatePicker({ el: date });
    }
  });
  // Original CheckSave is not bound to bt_ok. Keep server validation authoritative.
}());
