/* Settings was one page with anchors (#keys, #kindle, #backups ...); each part is a page of its own now. A link or a bookmark
   to an old anchor lands on Account, and this sends it to the page that holds its part. Nothing else is stored or changed. */
(function () {
  "use strict";
  var to = {
    appearance: "/settings/appearance", editor: "/settings/writing", keys: "/settings/agents",
    kindle: "/settings/mail#kindle", digest: "/settings/mail#digest", progress: "/settings/studio#progress", studio: "/settings/studio",
    backups: "/admin/backups"
  }, h = window.location.hash.slice(1);
  if (Object.prototype.hasOwnProperty.call(to, h)) window.location.replace(to[h]);
})();
