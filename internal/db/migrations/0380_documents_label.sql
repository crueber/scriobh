-- 0380 a chapter's label: one short free-text word or phrase ("flashback", "check dates")
-- that the cards and the list show as a chip and filter by. Empty for none.

ALTER TABLE documents ADD COLUMN label TEXT NOT NULL DEFAULT '';
