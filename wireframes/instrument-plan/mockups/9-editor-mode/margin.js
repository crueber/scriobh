/* margin.js: lays the notes of a chapter beside their lines, in Edit.
   Every mark is an anchor in the text ([data-a="x"]) and every note is a <details class="mn" data-for="x"> that the server put
   next to its paragraph. This script only READS the text's layout and WRITES the notes' top and --dy. It never touches a word.
   Below 1280 px nothing is written: the notes stay where the server put them, under their paragraph, which is the phone's fold.
   In Write the same notes are in the page, hidden, and the one that is open is placed by this same function. */
(function () {
  "use strict";
  var page = document.querySelector(".page");
  if (!page || !page.querySelector(".mn")) return;
  var GAP = 10, LEAD = 17;                        /* LEAD: half of a note's first row, where its leader leaves it */
  var wide = matchMedia("(min-width: 1280px)");

  function anchor(n) { return page.querySelector('[data-a="' + n.getAttribute("data-for") + '"]'); }

  function lay() {
    var notes = [].slice.call(page.querySelectorAll(".mn"));
    if (!wide.matches) {
      notes.forEach(function (n) { n.style.top = ""; n.style.removeProperty("--dy"); });
      return;
    }
    var pr = page.getBoundingClientRect(), floor = 0, head = page.querySelector(".showm, .mhead");
    if (head) floor = head.getBoundingClientRect().bottom - pr.top + GAP;
    var rows = [];
    notes.forEach(function (n) {
      var a = anchor(n);
      if (!a || !n.getClientRects().length) return;            /* a kind that is hidden, or a note Write is not showing */
      var r = a.getClientRects()[0] || a.getBoundingClientRect();
      var block = getComputedStyle(a).display === "block";     /* a whole paragraph: aim at its first line */
      rows.push({ n: n, y: r.top - pr.top + (block ? 16 : r.height / 2), x: r.left });
    });
    rows.sort(function (p, q) { return p.y - q.y || p.x - q.x; });
    var bottom = floor;
    rows.forEach(function (o) {
      var top = Math.max(o.y - LEAD, bottom);
      o.n.style.top = Math.round(top) + "px";
      o.n.style.setProperty("--dy", Math.round(top + LEAD - o.y) + "px");
      bottom = top + o.n.offsetHeight + GAP;
    });
  }

  /* one note is "now" (the accent): the one open under the caret or the pointer */
  page.addEventListener("click", function (e) {
    var a = e.target.closest("[data-a], [data-of]");
    if (!a) return;
    var id = a.getAttribute("data-a") || a.getAttribute("data-of");
    var n = page.querySelector('.mn[data-for="' + id + '"]');
    if (!n) return;
    [].forEach.call(page.querySelectorAll(".mn.now"), function (h) { h.classList.remove("now"); });
    n.open = true; n.classList.add("now"); lay();
  });
  page.addEventListener("toggle", lay, true);

  /* Show in the margin: a kind goes from the margin and from the text's marks; the words never move */
  var show = page.querySelector(".showm");
  if (show) show.addEventListener("change", function (e) {
    var kinds = (e.target.getAttribute("data-kinds") || "").split(" ");
    kinds.forEach(function (k) {
      page.classList.toggle("hide-" + k, !e.target.checked);
      [].forEach.call(page.querySelectorAll('.mn[data-kind="' + k + '"]'), function (n) { n.classList.toggle("hide", !e.target.checked); });
    });
    lay();
  });

  wide.addEventListener("change", lay);
  addEventListener("resize", lay);
  if (window.ResizeObserver) new ResizeObserver(lay).observe(page);
  (document.fonts && document.fonts.ready ? document.fonts.ready : Promise.resolve()).then(lay);
  lay();
})();
