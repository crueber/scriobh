package canons

import (
	"context"
	"database/sql"

	"github.com/crueber/scriobh/internal/db"
	"github.com/crueber/scriobh/internal/domain/canonaccess"
	"github.com/crueber/scriobh/internal/ops"
)

// A project has at most one primary Canon (projects.canon_id) and may
// reference any number of others, read-only, as a whole. A Canon may
// reference others the same way. Whoever creates a reference must be able to
// read the target: an unseen Canon is "not found", like a missing one.
// References are not followed twice: a project sees its primary, the
// Canons it references itself, and nothing beyond.

func registerRefs(r *ops.Registry) {
	ops.Register(r, ops.Op{
		Name: "project.canon.get", Method: "GET", Path: "/api/v1/projects/{id}/canon",
		Desc: "A project's Canon wiring: its primary Canon and the whole Canons it references. A Canon the caller is not a member of is not named; it is counted in hidden, because project access never grants the Canon.",
		Auth: ops.RequireProject(ops.ProjectReader),
	}, projectCanonGet)
	ops.Register(r, ops.Op{
		Name: "project.canon.set", Method: "PUT", Path: "/api/v1/projects/{id}/canon",
		Desc: "Set or clear a project's primary Canon (canon_id empty clears it). Project owner, who must also be an editor of the Canon. " +
			"With dry_run it only reports the effect: entities that enter and leave the project, and the overrides that become dormant (kept, but unused until their Canon is back in scope). " +
			"Setting a Canon the project already references makes it primary and drops the now-redundant reference.",
		Auth: ops.RequireProject(ops.ProjectOwner),
	}, projectCanonSet)
	ops.Register(r, ops.Op{
		Name: "project.canon.ref.add", Method: "POST", Path: "/api/v1/projects/{id}/canon/refs", Status: 200,
		Desc: "Reference a whole Canon from a project, read-only: its entities appear in the project's resolved entities and in the mirror's canon/ folder, and cannot be edited from the project. " +
			"Project owner, who must be able to read the target Canon. Adding one that is already referenced does nothing; the primary cannot also be referenced.",
		Auth: ops.RequireProject(ops.ProjectOwner),
	}, projectRefAdd)
	ops.Register(r, ops.Op{
		Name: "project.canon.ref.remove", Method: "DELETE", Path: "/api/v1/projects/{id}/canon/refs",
		Desc: "Stop referencing a Canon from a project. Project owner. Overrides the project made for its entities are kept, dormant.",
		Auth: ops.RequireProject(ops.ProjectOwner),
	}, projectRefRemove)
	ops.Register(r, ops.Op{
		Name: "canon.ref.add", Method: "POST", Path: "/api/v1/canons/{id}/refs", Status: 200,
		Desc: "Reference another Canon from this one, read-only (a shared cosmology, a common history, a house style). Owner of this Canon, who must be able to read the target. Does nothing if already referenced.",
		Auth: ops.RequireCanon(canonaccess.Owner),
	}, canonRefAdd)
	ops.Register(r, ops.Op{
		Name: "canon.ref.remove", Method: "DELETE", Path: "/api/v1/canons/{id}/refs",
		Desc: "Stop referencing another Canon. Owner of this Canon.",
		Auth: ops.RequireCanon(canonaccess.Owner),
	}, canonRefRemove)
}

// ---- project.canon.get ----------------------------------------------------------------------

// ProjectIn names a project.
type ProjectIn struct {
	ID string `path:"id" json:"-" desc:"Project id."`
}

// ProjectRef lets the registry authorize by membership.
func (in ProjectIn) ProjectRef() string { return in.ID }

// Wiring is a project's Canon links.
type Wiring struct {
	Primary    *Reference  `json:"primary" desc:"The primary Canon, when the caller can read it; null when there is none or the caller is not a member of it."`
	HasPrimary bool        `json:"has_primary" desc:"True when the project has a primary Canon, whether or not the caller may see it."`
	References []Reference `json:"references" desc:"Whole Canons the project references that the caller can read."`
	Hidden     int         `json:"hidden" desc:"Canons the project uses that the caller is not a member of. Counted, never named."`
}

// WiringItem wraps a Wiring.
type WiringItem struct {
	Item Wiring `json:"item"`
}

func projectCanonGet(c *ops.Ctx, in ProjectIn) (WiringItem, error) {
	w, err := loadWiring(c, c.DB().Read(), c.P, in.ID)
	return WiringItem{Item: w}, err
}

func loadWiring(ctx context.Context, q querier, p ops.Principal, projectID string) (Wiring, error) {
	userID := p.UserID
	w := Wiring{References: []Reference{}}
	var primary sql.NullString
	if err := q.QueryRowContext(ctx, `SELECT canon_id FROM projects WHERE id = ? AND deleted_at IS NULL`, projectID).Scan(&primary); err != nil {
		return w, ops.NotFound("project")
	}
	name := func(id string) (string, bool) {
		var n string
		if err := q.QueryRowContext(ctx, `SELECT name FROM canons WHERE id = ? AND deleted_at IS NULL`, id).Scan(&n); err != nil {
			return "", false
		}
		return n, true
	}
	if primary.Valid {
		w.HasPrimary = true
		if canonaccess.CanRead(ctx, q, userID, primary.String) {
			n, _ := name(primary.String)
			w.Primary = &Reference{CanonID: primary.String, Name: n, Mode: "reference"}
		} else {
			w.Hidden++
		}
	}
	if p.ProjectID != "" {
		return w, nil // a project key sees its primary Canon and nothing it references
	}
	rows, err := q.QueryContext(ctx, `SELECT r.id, r.target_canon_id, c.name, r.mode FROM canon_refs r
		JOIN canons c ON c.id = r.target_canon_id
		WHERE r.owner_kind = 'project' AND r.owner_id = ? AND c.deleted_at IS NULL ORDER BY c.name, c.id`, projectID)
	if err != nil {
		return w, err
	}
	var all []Reference
	for rows.Next() {
		var r Reference
		if err := rows.Scan(&r.ID, &r.CanonID, &r.Name, &r.Mode); err != nil {
			rows.Close()
			return w, err
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return w, err
	}
	if err := rows.Close(); err != nil {
		return w, err
	}
	for _, r := range all {
		if canonaccess.CanRead(ctx, q, userID, r.CanonID) {
			w.References = append(w.References, r)
		} else {
			w.Hidden++
		}
	}
	return w, nil
}

// ---- project.canon.set ------------------------------------------------------------------------

// SetIn sets a project's primary Canon.
type SetIn struct {
	ID      string `path:"id" json:"-" desc:"Project id."`
	CanonID string `json:"canon_id" desc:"The new primary Canon; empty to clear it."`
	DryRun  bool   `json:"dry_run,omitempty" desc:"Only report what would change."`
}

// ProjectRef lets the registry authorize by membership.
func (in SetIn) ProjectRef() string { return in.ID }

// SetOut is the effect of setting a primary Canon.
type SetOut struct {
	DryRun           bool   `json:"dry_run"`
	Changed          bool   `json:"changed" desc:"False when the project already had this primary."`
	ProjectID        string `json:"project_id"`
	PreviousCanonID  string `json:"previous_canon_id"`
	CanonID          string `json:"canon_id"`
	EntitiesEntering int    `json:"entities_entering" desc:"Live entities of the new primary that the project will now show."`
	EntitiesLeaving  int    `json:"entities_leaving" desc:"Live entities of the old primary that the project will stop showing (unless it still references that Canon)."`
	OverridesKept    int    `json:"overrides_kept" desc:"Overrides of the project that apply to entities still in scope."`
	OverridesDormant int    `json:"overrides_dormant" desc:"Overrides of the project that will stop applying because their entity leaves scope. They are kept and apply again if it returns."`
	ReferenceDropped bool   `json:"reference_dropped" desc:"The project referenced the new primary as a whole; that reference is redundant and is removed."`
}

func projectCanonSet(c *ops.Ctx, in SetIn) (SetOut, error) {
	if c.P.Pinned() {
		return SetOut{}, ops.Forbidden("a key restricted to one project or canon cannot change which Canon a project uses")
	}
	if in.DryRun {
		tx, err := c.DB().Read().BeginTx(c, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return SetOut{}, err
		}
		defer tx.Rollback()
		return setPrimaryRun(c, tx, in, false)
	}
	var out SetOut
	err := c.DB().WithTx(c, func(tx *sql.Tx) error {
		var err error
		out, err = setPrimaryRun(c, tx, in, true)
		return err
	})
	return out, err
}

// setPrimaryRun is the one engine behind project.canon.set and canon.primary.set: it works out what changing a
// project's primary Canon does and, when write is true, does it, inside tx.
func setPrimaryRun(c *ops.Ctx, tx *sql.Tx, in SetIn, write bool) (SetOut, error) {
	var out SetOut
	run := func(tx *sql.Tx, write bool) error {
		var prev sql.NullString
		if err := tx.QueryRow(`SELECT canon_id FROM projects WHERE id = ? AND deleted_at IS NULL`, in.ID).Scan(&prev); err != nil {
			return ops.NotFound("project")
		}
		if in.CanonID != "" {
			role, ok := canonaccess.Role(c, tx, c.P.UserID, in.CanonID)
			if !ok {
				return ops.NotFound("canon")
			}
			if !canonaccess.AtLeast(role, canonaccess.Editor) {
				return ops.Forbidden("you need to be an editor of that Canon to make it a project's primary")
			}
		}
		out = SetOut{DryRun: in.DryRun, ProjectID: in.ID, PreviousCanonID: prev.String, CanonID: in.CanonID}
		out.Changed = prev.String != in.CanonID
		if !out.Changed {
			return nil
		}
		// Scope after the change: the new primary plus the project's references.
		inScope := map[string]bool{}
		if in.CanonID != "" {
			inScope[in.CanonID] = true
		}
		rows, err := tx.QueryContext(c, `SELECT target_canon_id FROM canon_refs WHERE owner_kind = 'project' AND owner_id = ?`, in.ID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			if id == in.CanonID {
				out.ReferenceDropped = true
				continue
			}
			inScope[id] = true
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		count := func(q string, args ...any) (int, error) {
			var n int
			err := tx.QueryRow(q, args...).Scan(&n)
			return n, err
		}
		if in.CanonID != "" {
			if out.EntitiesEntering, err = count(`SELECT count(*) FROM entities WHERE canon_id = ? AND trashed_at IS NULL`, in.CanonID); err != nil {
				return err
			}
		}
		if prev.Valid && !inScope[prev.String] {
			if out.EntitiesLeaving, err = count(`SELECT count(*) FROM entities WHERE canon_id = ? AND trashed_at IS NULL`, prev.String); err != nil {
				return err
			}
		}
		orows, err := tx.QueryContext(c, `SELECT e.canon_id FROM project_entity_overrides o JOIN entities e ON e.id = o.entity_id WHERE o.project_id = ?`, in.ID)
		if err != nil {
			return err
		}
		for orows.Next() {
			var cid string
			if err := orows.Scan(&cid); err != nil {
				orows.Close()
				return err
			}
			if inScope[cid] {
				out.OverridesKept++
			} else {
				out.OverridesDormant++
			}
		}
		if err := orows.Err(); err != nil {
			_ = orows.Close()
			return err
		}
		if err := orows.Close(); err != nil {
			return err
		}
		if !write {
			return nil
		}
		var v any
		if in.CanonID != "" {
			v = in.CanonID
		}
		if _, err := tx.Exec(`UPDATE projects SET canon_id = ? WHERE id = ?`, v, in.ID); err != nil {
			return err
		}
		if out.ReferenceDropped {
			if _, err := tx.Exec(`DELETE FROM canon_refs WHERE owner_kind = 'project' AND owner_id = ? AND target_canon_id = ?`, in.ID, in.CanonID); err != nil {
				return err
			}
		}
		// The project's own folder changes, and so does whether each Canon
		// involved still has a standalone mirror.
		c.Emit(ops.Event{Type: "project.canon.set", ProjectID: in.ID, Payload: map[string]any{"canon_id": in.CanonID, "previous": prev.String}})
		if prev.Valid {
			c.Emit(ops.Event{Type: "canon.attached", CanonID: prev.String, Payload: map[string]any{"project_id": in.ID, "primary": false}})
		}
		if in.CanonID != "" {
			c.Emit(ops.Event{Type: "canon.attached", CanonID: in.CanonID, Payload: map[string]any{"project_id": in.ID, "primary": true}})
		}
		c.Audit(ops.AuditEntry{Action: "project.canon.set", TargetType: "project", TargetID: in.ID,
			Detail: map[string]any{"canon_id": in.CanonID, "previous": prev.String}})
		return c.FlushTo(tx)
	}
	err := run(tx, write)
	return out, err
}

// ---- references ----------------------------------------------------------------------------------------

// RefAddIn adds a whole-Canon reference to a project.
type RefAddIn struct {
	ID      string `path:"id" json:"-" desc:"Project id."`
	CanonID string `json:"canon_id" desc:"The Canon to reference."`
}

// ProjectRef lets the registry authorize by membership.
func (in RefAddIn) ProjectRef() string { return in.ID }

// Validate checks the shape.
func (in *RefAddIn) Validate() error {
	if in.CanonID == "" {
		return ops.Invalid("canon_id", "Say which Canon to reference.")
	}
	return nil
}

// RefItem wraps a reference and says whether this call created it.
type RefItem struct {
	Item    Reference `json:"item"`
	Created bool      `json:"created" desc:"False when the reference already existed."`
}

func projectRefAdd(c *ops.Ctx, in RefAddIn) (RefItem, error) {
	if c.P.Pinned() {
		return RefItem{}, ops.Forbidden("a key restricted to one project or canon cannot change which Canons a project uses")
	}
	return addRef(c, "project", in.ID, in.CanonID)
}

func addRef(c *ops.Ctx, kind, ownerID, target string) (RefItem, error) {
	var out RefItem
	err := c.DB().WithTx(c, func(tx *sql.Tx) error {
		if !canonaccess.CanRead(c, tx, c.P.UserID, target) {
			return ops.NotFound("canon")
		}
		switch kind {
		case "project":
			var primary sql.NullString
			if err := tx.QueryRow(`SELECT canon_id FROM projects WHERE id = ?`, ownerID).Scan(&primary); err != nil {
				return ops.NotFound("project")
			}
			if primary.String == target {
				return ops.Conflict("That is the project's primary Canon; it is already part of the project.")
			}
		default:
			if ownerID == target {
				return ops.Invalid("target_id", "A Canon cannot reference itself.")
			}
		}
		var name string
		if err := tx.QueryRow(`SELECT name FROM canons WHERE id = ?`, target).Scan(&name); err != nil {
			return ops.NotFound("canon")
		}
		var existing string
		err := tx.QueryRow(`SELECT id FROM canon_refs WHERE owner_kind = ? AND owner_id = ? AND target_canon_id = ?`, kind, ownerID, target).Scan(&existing)
		if err == nil {
			out = RefItem{Item: Reference{ID: existing, CanonID: target, Name: name, Mode: "reference"}}
			return nil
		}
		if err != sql.ErrNoRows {
			return err
		}
		id := db.NewID("ref")
		if _, err := tx.Exec(`INSERT INTO canon_refs(id, owner_kind, owner_id, target_canon_id, mode, created_by, created_at) VALUES (?,?,?,?,?,?,?)`,
			id, kind, ownerID, target, "reference", c.P.UserID, db.Now()); err != nil {
			return err
		}
		out = RefItem{Item: Reference{ID: id, CanonID: target, Name: name, Mode: "reference"}, Created: true}
		ev := ops.Event{Type: kind + ".canon.ref.added", Payload: map[string]any{"target_canon_id": target}}
		if kind == "project" {
			ev.ProjectID = ownerID
		} else {
			ev.CanonID = ownerID
		}
		c.Emit(ev)
		// The target's standalone state and the projects that follow it are
		// unchanged, but the referencing side's projection is not.
		c.Audit(ops.AuditEntry{Action: kind + ".canon.ref.add", TargetType: kind, TargetID: ownerID, Detail: map[string]any{"target_canon_id": target}})
		return c.FlushTo(tx)
	})
	return out, err
}

// RefRemoveIn removes a project's reference.
type RefRemoveIn struct {
	ID      string `path:"id" json:"-" desc:"Project id."`
	CanonID string `query:"canon_id" desc:"The referenced Canon."`
}

// ProjectRef lets the registry authorize by membership.
func (in RefRemoveIn) ProjectRef() string { return in.ID }

// Validate checks the shape.
func (in *RefRemoveIn) Validate() error {
	if in.CanonID == "" {
		return ops.Invalid("canon_id", "Say which Canon to stop referencing.")
	}
	return nil
}

// RefRemoveOut reports a removal.
type RefRemoveOut struct {
	Removed bool `json:"removed" desc:"False when there was no such reference."`
}

func projectRefRemove(c *ops.Ctx, in RefRemoveIn) (RefRemoveOut, error) {
	if c.P.Pinned() {
		return RefRemoveOut{}, ops.Forbidden("a key restricted to one project or canon cannot change which Canons a project uses")
	}
	return removeRef(c, "project", in.ID, in.CanonID)
}

func removeRef(c *ops.Ctx, kind, ownerID, target string) (RefRemoveOut, error) {
	var out RefRemoveOut
	err := c.DB().WithTx(c, func(tx *sql.Tx) error {
		res, err := tx.Exec(`DELETE FROM canon_refs WHERE owner_kind = ? AND owner_id = ? AND target_canon_id = ?`, kind, ownerID, target)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return nil
		}
		out.Removed = true
		ev := ops.Event{Type: kind + ".canon.ref.removed", Payload: map[string]any{"target_canon_id": target}}
		if kind == "project" {
			ev.ProjectID = ownerID
		} else {
			ev.CanonID = ownerID
		}
		c.Emit(ev)
		c.Audit(ops.AuditEntry{Action: kind + ".canon.ref.remove", TargetType: kind, TargetID: ownerID, Detail: map[string]any{"target_canon_id": target}})
		return c.FlushTo(tx)
	})
	return out, err
}

// CanonRefAddIn adds a reference from one Canon to another.
type CanonRefAddIn struct {
	ID       string `path:"id" json:"-" desc:"The referencing Canon's id."`
	TargetID string `json:"target_id" ref:"canon" desc:"The Canon to reference."`
}

// CanonRef lets the registry authorize by membership.
func (in CanonRefAddIn) CanonRef() string { return in.ID }

// Validate checks the shape.
func (in *CanonRefAddIn) Validate() error {
	if in.TargetID == "" {
		return ops.Invalid("target_id", "Say which Canon to reference.")
	}
	return nil
}

func canonRefAdd(c *ops.Ctx, in CanonRefAddIn) (RefItem, error) {
	if c.P.Pinned() {
		return RefItem{}, ops.Forbidden("a key restricted to one project or canon cannot reference another Canon")
	}
	return addRef(c, "canon", in.ID, in.TargetID)
}

// CanonRefRemoveIn removes a reference from one Canon to another.
type CanonRefRemoveIn struct {
	ID       string `path:"id" json:"-" desc:"The referencing Canon's id."`
	TargetID string `query:"target_id" ref:"canon" desc:"The referenced Canon."`
}

// CanonRef lets the registry authorize by membership.
func (in CanonRefRemoveIn) CanonRef() string { return in.ID }

// Validate checks the shape.
func (in *CanonRefRemoveIn) Validate() error {
	if in.TargetID == "" {
		return ops.Invalid("target_id", "Say which Canon to stop referencing.")
	}
	return nil
}

func canonRefRemove(c *ops.Ctx, in CanonRefRemoveIn) (RefRemoveOut, error) {
	if c.P.Pinned() {
		return RefRemoveOut{}, ops.Forbidden("a key restricted to one project or canon cannot change which Canons this Canon references")
	}
	return removeRef(c, "canon", in.ID, in.TargetID)
}
