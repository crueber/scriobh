package mirror

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/crueber/scriobh/internal/domain/entities"
	"github.com/crueber/scriobh/internal/ops"
)

// A Canon that no project uses as its primary has a mirror of its own, so
// "a Canon can be created, edited and exported with no project open" has
// files to show for it:
//
//	canon-<slug>--<id suffix>/
//	  canon.json     manifest: settings, field definitions, references, every entity and its hash
//	  README.md           says the folder is generated
//	  entities/<kind>/    one Markdown file per entity, with front matter
//	  timeline.md         placeholder until the timeline is written
//
// A Canon that is some project's primary has no folder of its own: its
// entities are in that project's canon/ folder (with that book's
// overrides), and the standalone folder is removed when a project takes it
// over, and written again when the last such project lets it go.
//
// The machinery is the project's: the same state record under .state/, the same
// per-file diffing, debounce, retry and start-up check. Only what is rendered
// and what fingerprints it differ.

const (
	// CanonManifestName is a standalone Canon folder's manifest.
	CanonManifestName = "canon.json"
	projectionPrefix  = "canon/"
	canonDirPrefix    = "canon-"
)

// carried reports whether a recorded file is part of the canon/ entity
// projection, which a flush carries forward while its fingerprint is unchanged.
// The research under canon/research/ is not: it is rendered every time.
func carried(name string) bool {
	return strings.HasPrefix(name, projectionPrefix) && !strings.HasPrefix(name, projectResearch)
}

// preCanon reports whether a project's folder was written before the Compendium was renamed the Canon (v3.0): its
// projection is under compendium/, which the next flush moves to canon/. The start-up check flushes such a project
// at once, so the mirror and the next Git push do not wait for the book's next edit. A standalone Canon's folder
// needs no such check: its manifest is now canon.json, so the old folder already looks unwritten.
func preCanon(st *diskState) bool {
	for name := range st.Files {
		if strings.HasPrefix(name, "compendium/") {
			return true
		}
	}
	return false
}

// isCanonID reports whether a mirror key names a Canon. Project ids
// start prj_, Canon ids cmp_.
func isCanonID(id string) bool { return strings.HasPrefix(id, "cmp_") }

// canonDirName is the folder of a standalone Canon: slugs are unique
// per owner only, so the id's last six characters make the name unambiguous.
func canonDirName(id, slug string) string {
	s := strings.Trim(unsafeName.ReplaceAllString(strings.ToLower(slug), "-"), "-")
	if s == "" {
		s = "canon"
	}
	if len(s) > 48 {
		s = strings.Trim(s[:48], "-")
	}
	return canonDirPrefix + s + "--" + idSuffix(id)
}

// CanonPurged is the purge hook for a Canon: it cancels pending work
// and removes the folder. The Canon is gone from the database, so the
// flush that follows finds nothing to write and removes what it recorded.
func (m *Mirror) CanonPurged(ctx context.Context, canonID string) {
	m.ProjectPurged(ctx, canonID)
}

// flushCanon brings one standalone Canon's folder in line with the
// database, or removes it when the Canon is gone or a project now uses it.
func (m *Mirror) flushCanon(ctx context.Context, p *project, id string, st *diskState, force bool) (changed, removed bool, err error) {
	fps, err := canonFingerprints(ctx, m.o.DB.Read(), id)
	if err != nil {
		return false, false, err
	}
	fp, live := fps[id]
	if !live {
		ch, err := m.removeProject(p, st)
		return ch, true, err
	}
	set, err := entities.LoadCanon(ctx, m.o.DB, id, CanonManifestName, "scriobh-canon", false)
	if err != nil {
		// Only a Canon that is really gone loses its folder. A busy read or
		// a cancelled context is retried, as it is for a project.
		if ops.AsError(err).Code == ops.CodeNotFound {
			ch, rerr := m.removeProject(p, st)
			return ch, true, rerr
		}
		return false, false, err
	}
	if !set.Meta.Standalone {
		ch, err := m.removeProject(p, st)
		return ch, true, err
	}
	files := set.MirrorFiles()
	exFiles, ext, _, _, err := m.extras(ctx, id)
	if err != nil {
		return false, false, err
	}
	for n, b := range exFiles {
		files[n] = b
	}
	next, changedPaths, err := m.apply(id, st, canonDirName(id, set.DirSlug()), files, ext, false, force)
	next.Fingerprint = fp
	if err != nil {
		next.Fingerprint = ""
	}
	// A folder adopted from before the Canon rename (v3.0) without a state record still holds its old manifest. No
	// one but the mirror writes a file of that name, so it goes.
	if old := filepath.Join(m.root, next.Dir, "compendium.json"); err == nil && next.Dir != "" && m.exists(old) {
		if rerr := m.fs.Remove(old); rerr == nil {
			changedPaths = append(changedPaths, "compendium.json")
		}
	}
	if len(changedPaths) > 0 {
		next.WrittenAt = m.stamp()
	}
	if serr := m.saveState(p, id, next); serr != nil && err == nil {
		err = fmt.Errorf("recording what was written: %s", cause(serr))
	}
	return len(changedPaths) > 0, false, err
}

// findCanonDir looks for a folder that is plainly this Canon's when
// no state says where it is: the name ends with the id suffix and the manifest
// carries the id.
func (m *Mirror) findCanonDir(id string) string {
	entries, err := m.fs.ReadDir(m.root)
	if err != nil {
		return ""
	}
	suffix := "--" + idSuffix(id)
	for _, e := range entries {
		if !e.IsDir() || !strings.HasSuffix(e.Name(), suffix) {
			continue
		}
		// A folder written before the Canon rename (v3.0) is compendium-<slug>--<id> with a compendium.json that
		// names the id under "compendium". It is adopted, and the flush gives it the new names.
		manifest := CanonManifestName
		switch {
		case strings.HasPrefix(e.Name(), canonDirPrefix):
		case strings.HasPrefix(e.Name(), "compendium-"):
			manifest = "compendium.json"
		default:
			continue
		}
		b, err := m.fs.ReadFile(filepath.Join(m.root, e.Name(), manifest))
		if err != nil {
			continue
		}
		var mf struct {
			Canon struct {
				ID string `json:"id"`
			} `json:"canon"`
			Old struct {
				ID string `json:"id"`
			} `json:"compendium"`
		}
		if json.Unmarshal(b, &mf) == nil && (mf.Canon.ID == id || mf.Old.ID == id) {
			return e.Name()
		}
	}
	return ""
}
