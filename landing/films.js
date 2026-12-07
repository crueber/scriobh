// Plays the two long videos inside the page, from YouTube's no-cookie player, and only after someone presses one.
// Until then the page loads nothing from YouTube: each video is a poster kept here and a plain link to it there, and
// without this script that link is all it is. This file makes no request of its own; the player it adds does.
(function () {
  var links = document.querySelectorAll("a[data-yt]");
  Array.prototype.forEach.call(links, function (a) {
    a.addEventListener("click", function (e) {
      var id = a.getAttribute("data-yt") || "";
      if (!/^[A-Za-z0-9_-]{11}$/.test(id)) return; // not a video id: follow the link instead
      e.preventDefault();
      var f = document.createElement("iframe");
      f.src = "https://www.youtube-nocookie.com/embed/" + id + "?autoplay=1&rel=0";
      f.title = a.getAttribute("data-title") || "Video";
      f.allow = "autoplay; encrypted-media; picture-in-picture; fullscreen";
      f.allowFullscreen = true;
      f.referrerPolicy = "strict-origin-when-cross-origin"; // the player refuses to start without the page's origin
      f.width = "1280";
      f.height = "720";
      f.className = "film-frame";
      a.replaceWith(f);
      f.focus();
    });
  });
})();
