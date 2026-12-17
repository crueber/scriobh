/* Scríobh: the library's shelf. A right click on a book opens the same menu as its ··· mark (the mark is a link, so a keyboard reaches it with Tab). */
(function () {
  "use strict";
  document.addEventListener("contextmenu", function (e) {
    var t = e.target, b = t && t.closest && t.closest(".book"), m = b && b.querySelector(".more");
    if (m && !t.closest("input,textarea,select,[contenteditable],dialog[open]")) { e.preventDefault(); m.click(); }
  });
})();
