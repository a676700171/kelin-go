(function () {
  "use strict";
  var background = document.getElementById("userinfobg");
  if (!background || !background.hasAttribute("data-userinfo-background-url")) return;
  background.addEventListener("click", function (event) {
    // Preserve the two real foreground actions instead of swallowing them.
    if (event.target.closest("a")) return;
    var target = background.getAttribute("data-userinfo-background-url");
    if (target) window.location.assign(target);
  });
}());
