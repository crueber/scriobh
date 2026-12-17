-- 1821 suggestions from a share link: a reader of a comment link may suggest a change (F-243). The suggestion is a
-- row like any other, with author_id NULL and the reader's name kept as author_label (as for a Word author), and
-- share_id naming the link that took it, as comments.share_id does. A name is text only: nothing follows from it,
-- and it is shown with "(from a link)", never as a bare name. client_key is a hash of what was sent, so the same
-- suggestion sent twice within a minute is answered with the first.

ALTER TABLE suggestions ADD COLUMN share_id TEXT;
ALTER TABLE suggestions ADD COLUMN client_key TEXT;
CREATE INDEX suggestions_share ON suggestions(share_id, created_at) WHERE share_id IS NOT NULL;
