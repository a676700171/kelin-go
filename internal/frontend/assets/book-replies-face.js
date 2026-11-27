(function () {
  "use strict";

  document.querySelectorAll("#book-view-quick-form, #book-replies-form").forEach(function (form) {
    var content = form.querySelector('textarea[name="content"]');
    var box = form.querySelector("[data-face-box]");
    var opener = form.querySelector("[data-face-open]");
    if (!content || !box || !opener) return;
    var backdrop = null;

    function close() {
      box.hidden = true;
      opener.setAttribute("aria-expanded", "false");
      if (backdrop) backdrop.remove();
      backdrop = null;
    }

    function storeCaret() {
      if (content.createTextRange && document.selection) {
        content.caretPos = document.selection.createRange().duplicate();
      }
    }

    ["select", "click", "keyup"].forEach(function (name) {
      content.addEventListener(name, storeCaret);
    });

    opener.addEventListener("click", function () {
      close();
      if (form.id === "book-view-quick-form") {
        backdrop = document.createElement("div");
        backdrop.id = "faceRe";
        backdrop.className = "kl-replies-face-backdrop";
        backdrop.setAttribute("aria-hidden", "true");
        backdrop.addEventListener("click", close);
        document.body.appendChild(backdrop);
      }
      box.hidden = false;
      opener.setAttribute("aria-expanded", "true");
    });

    box.addEventListener("click", function (event) {
      var item = event.target.closest("[data-face-insert]");
      if (item && box.contains(item)) {
        var text = item.getAttribute("data-face-insert");
        // Preserve original addubb: old IE caret replacement, otherwise append.
        if (content.createTextRange && content.caretPos) {
          var caret = content.caretPos;
          caret.text = caret.text.charAt(caret.text.length - 1) === " " ? text + " " : text;
        } else {
          content.value = content.value + text;
        }
      }
      close();
    });

    form.addEventListener("keydown", function (event) {
      if (event.key === "Escape" && !box.hidden) {
        close();
        opener.focus();
      }
    });
  });
})();
