-- 1990 The Compendium is renamed the Canon (docs/OPEN-QUESTIONS.md, "The Canon rename").
--
-- Tables, columns, indexes and triggers take the new name. It sorts after every
-- migration that names the old tables, so a fresh install and an upgrade run it
-- last and end with the same schema. SQLite rewrites the references inside
-- other tables' foreign keys and CHECKs on a rename; it cannot rename an index
-- or a trigger, so those are dropped first and created again under the new name.
-- canon_refs is rebuilt because its CHECK lists the stored owner kind, which
-- becomes 'canon'. IDs do not change.

-- 1. Triggers and indexes that carry the old name or read the old tables.
DROP TRIGGER attachments_usage_ins;
DROP TRIGGER attachments_usage_del;
DROP TRIGGER projects_compendium_exists_ins;
DROP TRIGGER projects_compendium_exists_upd;
DROP TRIGGER compendiums_detach_projects;
DROP TRIGGER projects_delete_refs;
DROP TRIGGER mentions_entity_ins;
DROP TRIGGER mentions_entity_upd;
DROP TRIGGER mentions_entity_del;
DROP TRIGGER mentions_alias_ins;
DROP TRIGGER mentions_alias_upd;
DROP TRIGGER mentions_alias_del;
DROP TRIGGER mentions_ref_ins;
DROP TRIGGER mentions_ref_del;
DROP TRIGGER mentions_primary;
DROP TRIGGER mentions_compendium_state;
DROP TRIGGER ai_work_compendium_access_removed;
DROP INDEX research_compendium_tree;
DROP INDEX research_compendium_status;
DROP INDEX tags_compendium_name;
DROP INDEX scratchpads_compendium;
DROP INDEX entities_name;
DROP INDEX entities_order;
DROP INDEX entities_kind;
DROP INDEX entity_relations_compendium;
DROP INDEX entity_redirects_compendium;
DROP INDEX timeline_events_order;
DROP INDEX attachments_compendium_sha;
DROP INDEX attachments_compendium_created;
DROP INDEX entity_text_compendium;
DROP INDEX research_text_compendium;
DROP INDEX compendiums_slug;
DROP INDEX compendiums_owner;
DROP INDEX compendium_members_user;
DROP INDEX projects_compendium;
DROP INDEX compendium_refs_target;
DROP INDEX compendium_exports_compendium;
DROP INDEX events_compendium;
DROP INDEX compendium_changes_source;
DROP INDEX compendium_changes_target;

-- 2. Columns, then tables (canon_refs is rebuilt in step 3).
ALTER TABLE projects RENAME COLUMN compendium_id TO canon_id;
ALTER TABLE documents RENAME COLUMN compendium_id TO canon_id;
ALTER TABLE research_notes RENAME COLUMN compendium_id TO canon_id;
ALTER TABLE tags RENAME COLUMN compendium_id TO canon_id;
ALTER TABLE scratchpads RENAME COLUMN compendium_id TO canon_id;
ALTER TABLE entities RENAME COLUMN compendium_id TO canon_id;
ALTER TABLE entity_relations RENAME COLUMN compendium_id TO canon_id;
ALTER TABLE entity_redirects RENAME COLUMN compendium_id TO canon_id;
ALTER TABLE timeline_events RENAME COLUMN compendium_id TO canon_id;
ALTER TABLE attachments RENAME COLUMN compendium_id TO canon_id;
ALTER TABLE entity_text RENAME COLUMN compendium_id TO canon_id;
ALTER TABLE research_text RENAME COLUMN compendium_id TO canon_id;
ALTER TABLE events RENAME COLUMN compendium_id TO canon_id;
ALTER TABLE compendium_members RENAME COLUMN compendium_id TO canon_id;
ALTER TABLE entity_field_defs RENAME COLUMN compendium_id TO canon_id;
ALTER TABLE compendium_exports RENAME COLUMN compendium_id TO canon_id;
ALTER TABLE api_keys RENAME COLUMN compendium_id TO canon_id;
ALTER TABLE compendiums RENAME TO canons;
ALTER TABLE compendium_members RENAME TO canon_members;
ALTER TABLE compendium_exports RENAME TO canon_exports;
ALTER TABLE compendium_changes RENAME TO canon_changes;

-- 3. canon_refs, with the owner kind 'canon'.
CREATE TABLE canon_refs (
  id                   TEXT PRIMARY KEY,
  owner_kind           TEXT NOT NULL CHECK (owner_kind IN ('project','canon')),
  owner_id             TEXT NOT NULL,
  target_canon_id TEXT NOT NULL REFERENCES canons(id) ON DELETE CASCADE,
  mode                 TEXT NOT NULL DEFAULT 'reference' CHECK (mode IN ('reference','copy')),
  created_by           TEXT,
  created_at           TEXT NOT NULL,
  UNIQUE (owner_kind, owner_id, target_canon_id)
);
INSERT INTO canon_refs (id, owner_kind, owner_id, target_canon_id, mode, created_by, created_at)
  SELECT id, CASE owner_kind WHEN 'compendium' THEN 'canon' ELSE owner_kind END, owner_id, target_compendium_id, mode, created_by, created_at FROM compendium_refs;
DROP TABLE compendium_refs;

-- 4. Indexes and triggers again, under the new names.
CREATE INDEX research_canon_tree ON research_notes(canon_id, parent_id, position) WHERE canon_id IS NOT NULL;
CREATE INDEX research_canon_status ON research_notes(canon_id, status) WHERE canon_id IS NOT NULL;
CREATE UNIQUE INDEX tags_canon_name ON tags(canon_id, name_key) WHERE canon_id IS NOT NULL;
CREATE UNIQUE INDEX scratchpads_canon ON scratchpads(user_id, canon_id) WHERE canon_id IS NOT NULL;
CREATE UNIQUE INDEX entities_name ON entities(canon_id, name_key) WHERE canon_id IS NOT NULL AND trashed_at IS NULL;
CREATE INDEX entities_order ON entities(canon_id, sort_key, id);
CREATE INDEX entities_kind ON entities(canon_id, kind, sort_key);
CREATE INDEX entity_relations_canon ON entity_relations(canon_id);
CREATE INDEX entity_redirects_canon ON entity_redirects(canon_id);
CREATE INDEX timeline_events_order ON timeline_events(canon_id, sort_start, id);
CREATE UNIQUE INDEX attachments_canon_sha ON attachments(canon_id, sha256) WHERE canon_id IS NOT NULL;
CREATE INDEX attachments_canon_created ON attachments(canon_id, created_at, id) WHERE canon_id IS NOT NULL;
CREATE INDEX entity_text_canon ON entity_text(canon_id);
CREATE INDEX research_text_canon ON research_text(canon_id) WHERE canon_id IS NOT NULL;
CREATE UNIQUE INDEX canons_slug ON canons(owner_id, slug);
CREATE INDEX canons_owner ON canons(owner_id, deleted_at);
CREATE INDEX canon_members_user ON canon_members(user_id);
CREATE INDEX projects_canon ON projects(canon_id) WHERE canon_id IS NOT NULL;
CREATE INDEX canon_refs_target ON canon_refs(target_canon_id);
CREATE INDEX canon_exports_canon ON canon_exports(canon_id, created_at);
CREATE INDEX events_canon ON events(canon_id, seq) WHERE canon_id IS NOT NULL;
CREATE INDEX canon_changes_source ON canon_changes(source_id, created_at);
CREATE INDEX canon_changes_target ON canon_changes(target_id, created_at);
CREATE TRIGGER attachments_usage_ins AFTER INSERT ON attachments BEGIN
  INSERT INTO file_usage(scope, bytes, files) VALUES ('instance', NEW.bytes, 1)
    ON CONFLICT(scope) DO UPDATE SET bytes = bytes + NEW.bytes, files = files + 1;
  INSERT INTO file_usage(scope, bytes, files) VALUES ('owner:' || COALESCE(NEW.project_id, NEW.canon_id), NEW.bytes, 1)
    ON CONFLICT(scope) DO UPDATE SET bytes = bytes + NEW.bytes, files = files + 1;
  INSERT INTO file_usage(scope, bytes, files) SELECT 'user:' || NEW.created_by, NEW.bytes, 1 WHERE NEW.created_by IS NOT NULL
    ON CONFLICT(scope) DO UPDATE SET bytes = bytes + NEW.bytes, files = files + 1;
END;
CREATE TRIGGER attachments_usage_del AFTER DELETE ON attachments BEGIN
  UPDATE file_usage SET bytes = bytes - OLD.bytes, files = files - 1 WHERE scope = 'instance';
  UPDATE file_usage SET bytes = bytes - OLD.bytes, files = files - 1 WHERE scope = 'owner:' || COALESCE(OLD.project_id, OLD.canon_id);
  UPDATE file_usage SET bytes = bytes - OLD.bytes, files = files - 1 WHERE scope = 'user:' || OLD.created_by;
  DELETE FROM file_usage WHERE files <= 0 AND scope IN ('owner:' || COALESCE(OLD.project_id, OLD.canon_id), 'user:' || OLD.created_by);
END;
CREATE TRIGGER projects_canon_exists_ins BEFORE INSERT ON projects
WHEN NEW.canon_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM canons WHERE id = NEW.canon_id)
BEGIN SELECT RAISE(ABORT, 'projects.canon_id must name a canon'); END;
CREATE TRIGGER projects_canon_exists_upd BEFORE UPDATE OF canon_id ON projects
WHEN NEW.canon_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM canons WHERE id = NEW.canon_id)
BEGIN SELECT RAISE(ABORT, 'projects.canon_id must name a canon'); END;
CREATE TRIGGER canons_detach_projects AFTER DELETE ON canons
BEGIN
  UPDATE projects SET canon_id = NULL WHERE canon_id = OLD.id;
  DELETE FROM canon_refs WHERE owner_kind = 'canon' AND owner_id = OLD.id;
END;
CREATE TRIGGER projects_delete_refs AFTER DELETE ON projects
BEGIN
  DELETE FROM canon_refs WHERE owner_kind = 'project' AND owner_id = OLD.id;
END;
CREATE TRIGGER mentions_entity_ins AFTER INSERT ON entities WHEN NEW.canon_id IS NOT NULL
BEGIN
  INSERT INTO mention_state(project_id, stamp)
    SELECT pid, lower(hex(randomblob(8))) FROM (
      SELECT id AS pid FROM projects WHERE canon_id = NEW.canon_id AND deleted_at IS NULL
      UNION SELECT owner_id FROM canon_refs WHERE owner_kind = 'project' AND target_canon_id = NEW.canon_id
      UNION SELECT l.project_id FROM project_entity_links l WHERE l.entity_id = NEW.id) s
    JOIN projects p ON p.id = s.pid WHERE true
    ON CONFLICT(project_id) DO UPDATE SET stamp = excluded.stamp;
END;
CREATE TRIGGER mentions_entity_upd AFTER UPDATE OF name, name_key, trashed_at ON entities
WHEN NEW.canon_id IS NOT NULL AND (OLD.name <> NEW.name OR OLD.name_key <> NEW.name_key OR OLD.trashed_at IS NOT NEW.trashed_at)
BEGIN
  INSERT INTO mention_state(project_id, stamp)
    SELECT pid, lower(hex(randomblob(8))) FROM (
      SELECT id AS pid FROM projects WHERE canon_id = NEW.canon_id AND deleted_at IS NULL
      UNION SELECT owner_id FROM canon_refs WHERE owner_kind = 'project' AND target_canon_id = NEW.canon_id
      UNION SELECT l.project_id FROM project_entity_links l WHERE l.entity_id = NEW.id) s
    JOIN projects p ON p.id = s.pid WHERE true
    ON CONFLICT(project_id) DO UPDATE SET stamp = excluded.stamp;
END;
CREATE TRIGGER mentions_entity_del AFTER DELETE ON entities WHEN OLD.canon_id IS NOT NULL
BEGIN
  INSERT INTO mention_state(project_id, stamp)
    SELECT pid, lower(hex(randomblob(8))) FROM (
      SELECT id AS pid FROM projects WHERE canon_id = OLD.canon_id AND deleted_at IS NULL
      UNION SELECT owner_id FROM canon_refs WHERE owner_kind = 'project' AND target_canon_id = OLD.canon_id
      UNION SELECT l.project_id FROM project_entity_links l WHERE l.entity_id = OLD.id) s
    JOIN projects p ON p.id = s.pid WHERE true
    ON CONFLICT(project_id) DO UPDATE SET stamp = excluded.stamp;
END;
CREATE TRIGGER mentions_alias_ins AFTER INSERT ON entity_aliases
BEGIN
  INSERT INTO mention_state(project_id, stamp)
    SELECT pid, lower(hex(randomblob(8))) FROM (
      SELECT p.id AS pid FROM entities e JOIN projects p ON p.canon_id = e.canon_id AND p.deleted_at IS NULL WHERE e.id = NEW.entity_id
      UNION SELECT r.owner_id FROM entities e JOIN canon_refs r ON r.owner_kind = 'project' AND r.target_canon_id = e.canon_id WHERE e.id = NEW.entity_id
      UNION SELECT l.project_id FROM project_entity_links l WHERE l.entity_id = NEW.entity_id) s
    JOIN projects p ON p.id = s.pid WHERE true
    ON CONFLICT(project_id) DO UPDATE SET stamp = excluded.stamp;
END;
CREATE TRIGGER mentions_alias_upd AFTER UPDATE OF alias_key, entity_id ON entity_aliases
WHEN OLD.alias_key <> NEW.alias_key OR OLD.entity_id <> NEW.entity_id
BEGIN
  INSERT INTO mention_state(project_id, stamp)
    SELECT pid, lower(hex(randomblob(8))) FROM (
      SELECT p.id AS pid FROM entities e JOIN projects p ON p.canon_id = e.canon_id AND p.deleted_at IS NULL WHERE e.id IN (OLD.entity_id, NEW.entity_id)
      UNION SELECT r.owner_id FROM entities e JOIN canon_refs r ON r.owner_kind = 'project' AND r.target_canon_id = e.canon_id WHERE e.id IN (OLD.entity_id, NEW.entity_id)
      UNION SELECT l.project_id FROM project_entity_links l WHERE l.entity_id IN (OLD.entity_id, NEW.entity_id)) s
    JOIN projects p ON p.id = s.pid WHERE true
    ON CONFLICT(project_id) DO UPDATE SET stamp = excluded.stamp;
END;
CREATE TRIGGER mentions_alias_del AFTER DELETE ON entity_aliases
BEGIN
  INSERT INTO mention_state(project_id, stamp)
    SELECT pid, lower(hex(randomblob(8))) FROM (
      SELECT p.id AS pid FROM entities e JOIN projects p ON p.canon_id = e.canon_id AND p.deleted_at IS NULL WHERE e.id = OLD.entity_id
      UNION SELECT r.owner_id FROM entities e JOIN canon_refs r ON r.owner_kind = 'project' AND r.target_canon_id = e.canon_id WHERE e.id = OLD.entity_id
      UNION SELECT l.project_id FROM project_entity_links l WHERE l.entity_id = OLD.entity_id) s
    JOIN projects p ON p.id = s.pid WHERE true
    ON CONFLICT(project_id) DO UPDATE SET stamp = excluded.stamp;
END;
CREATE TRIGGER mentions_ref_ins AFTER INSERT ON canon_refs WHEN NEW.owner_kind = 'project'
BEGIN
  INSERT INTO mention_state(project_id, stamp) SELECT NEW.owner_id, lower(hex(randomblob(8))) WHERE EXISTS (SELECT 1 FROM projects WHERE id = NEW.owner_id) ON CONFLICT(project_id) DO UPDATE SET stamp = excluded.stamp;
END;
CREATE TRIGGER mentions_ref_del AFTER DELETE ON canon_refs WHEN OLD.owner_kind = 'project'
BEGIN
  INSERT INTO mention_state(project_id, stamp) SELECT OLD.owner_id, lower(hex(randomblob(8))) WHERE EXISTS (SELECT 1 FROM projects WHERE id = OLD.owner_id) ON CONFLICT(project_id) DO UPDATE SET stamp = excluded.stamp;
END;
CREATE TRIGGER mentions_primary AFTER UPDATE OF canon_id ON projects
WHEN OLD.canon_id IS NOT NEW.canon_id
BEGIN
  INSERT INTO mention_state(project_id, stamp) VALUES (NEW.id, lower(hex(randomblob(8)))) ON CONFLICT(project_id) DO UPDATE SET stamp = excluded.stamp;
END;
CREATE TRIGGER mentions_canon_state AFTER UPDATE OF trashed_at, deleted_at ON canons
WHEN OLD.trashed_at IS NOT NEW.trashed_at OR OLD.deleted_at IS NOT NEW.deleted_at
BEGIN
  INSERT INTO mention_state(project_id, stamp)
    SELECT pid, lower(hex(randomblob(8))) FROM (
      SELECT id AS pid FROM projects WHERE canon_id = NEW.id AND deleted_at IS NULL
      UNION SELECT owner_id FROM canon_refs WHERE owner_kind = 'project' AND target_canon_id = NEW.id
      UNION SELECT l.project_id FROM project_entity_links l JOIN entities e ON e.id = l.entity_id WHERE e.canon_id = NEW.id) s
    JOIN projects p ON p.id = s.pid WHERE true
    ON CONFLICT(project_id) DO UPDATE SET stamp = excluded.stamp;
END;
CREATE TRIGGER ai_work_canon_access_removed AFTER DELETE ON canon_members
BEGIN
  DELETE FROM ai_reviews WHERE user_id = OLD.user_id AND kind IN ('continuity','extraction') AND project_id IN (
    SELECT id FROM projects WHERE canon_id = OLD.canon_id
    UNION
    SELECT owner_id FROM canon_refs WHERE owner_kind = 'project' AND target_canon_id = OLD.canon_id);
END;

-- 5. Stored names. Event types and audit actions use the op and event names,
-- which are now canon.*. The JSON details of past events and audit entries are
-- left as they were written. (Webhooks offer no Canon event, so their stored
-- subscriptions hold no old name.)
UPDATE events SET type = 'canon' || substr(type, 11) WHERE type LIKE 'compendium.%';
UPDATE events SET type = replace(type, '.compendium.', '.canon.') WHERE type LIKE '%.compendium.%';
UPDATE audit_log SET action = 'canon' || substr(action, 11) WHERE action LIKE 'compendium.%';
UPDATE audit_log SET action = replace(action, '.compendium.', '.canon.') WHERE action LIKE '%.compendium.%';
UPDATE audit_log SET target_type = 'canon' WHERE target_type = 'compendium';
