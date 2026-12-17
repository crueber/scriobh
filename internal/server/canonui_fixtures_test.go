package server

import (
	"github.com/crueber/scriobh/internal/domain/canons"
	"github.com/crueber/scriobh/internal/domain/projects"
	"github.com/crueber/scriobh/internal/ops"
)

// Fixtures for the template lint: every Canon page and fragment in each state a person can reach.

func canonFixture(role string) canons.Canon {
	return canons.Canon{ID: "cmp_a", Slug: "the-salt-bible", Name: "The Salt Road Bible", Kind: "fiction", Role: role, EntityCount: 42,
		Description: "Everyone and everywhere in the Salt Road books."}
}

func canonsFixture(state string, writer bool) canonsData {
	d := canonsData{State: state, CSRF: "tok_writer", IsWriter: writer}
	a, b := canonFixture("owner"), canonFixture("reader")
	b.ID, b.Slug, b.Name, b.Kind = "cmp_b", "tides", "Tides and Harbours", "nonfiction"
	switch state {
	case "archived":
		a.Archived = true
		d.Items = []canons.Canon{a}
	case "trashed":
		a.Trashed = true
		d.Items = []canons.Canon{a}
	case "empty":
		d.State = "active"
	default:
		d.Items = []canons.Canon{a, b}
	}
	return d
}

func canonOverviewFixture(role string) canonOverview {
	c := canonFixture(role)
	d := canonOverview{Canon: c, Slug: c.Slug, CSRF: "tok_writer", IsOwner: role == "owner", CanEdit: role != "reader", RoleWords: compRoleWords[role], Values: map[string]string{},
		Detail: canons.Detail{Canon: c, MemberCount: 3,
			Projects:   []canons.ProjectUse{{ID: "prj_a", Title: "The Salt Road", Relation: "primary"}, {ID: "prj_d", Title: "Hedgerow", Relation: "reference"}},
			References: []canons.Reference{{ID: "ref_1", CanonID: "cmp_b", Name: "Tides and Harbours", Mode: "reference"}}, HiddenProjects: 1, HiddenRefs: 1, ReferencedBy: 2}}
	if role == "owner" {
		d.ShowPeople = true
		d.Members = []canons.Member{{UserID: "usr_1", DisplayName: "Wren Writer", Email: "wren@example.com", Role: "owner"}, {UserID: "usr_2", DisplayName: "Ciara Reader", Email: "ciara@example.com", Role: "reader"}}
		d.RefChoices = []canons.Canon{{ID: "cmp_c", Name: "A Shared Cosmology"}}
	}
	return d
}

func projCanonFixture(primary, owner, preview bool) projCanonData {
	proj := ownerFixture(fixtureProjects()[0])
	d := projCanonData{Project: proj, Slug: proj.Slug, CSRF: "tok_writer", IsOwner: owner, Values: map[string]string{}, Slugs: map[string]string{"cmp_a": "the-salt-bible", "cmp_b": "tides"}}
	if primary {
		d.Wiring = canons.Wiring{HasPrimary: true, Primary: &canons.Reference{CanonID: "cmp_a", Name: "The Salt Road Bible"},
			References: []canons.Reference{{ID: "ref_1", CanonID: "cmp_b", Name: "Tides and Harbours"}}, Hidden: 1}
	}
	if owner {
		d.Choices = []canons.Canon{{ID: "cmp_c", Name: "A Shared Cosmology", Role: "owner"}}
		d.Editable = d.Choices
	}
	if preview {
		d.Preview = &canonPreview{TargetID: "cmp_c", TargetName: "A Shared Cosmology", Out: canons.PrimaryPlan{SetOut: canons.SetOut{Changed: true, EntitiesEntering: 12, EntitiesLeaving: 40, OverridesKept: 3, OverridesDormant: 2, ReferenceDropped: true}, MentionRowsLeaving: 7, KeysLosingCanon: 1, Fingerprint: "ab12"}}
	}
	return d
}

func peopleFixture(owner, primary bool) peopleData {
	proj := ownerFixture(fixtureProjects()[0])
	if !owner {
		proj.Role = ops.ProjectEditor
	}
	d := peopleData{Project: proj, Slug: proj.Slug, CSRF: "tok_writer", IsOwner: owner, HasPrimary: primary, Values: map[string]string{}}
	if owner {
		d.ShowMembers = true
		d.Members = []projects.Member{{UserID: "usr_1", DisplayName: "Wren Writer", Email: "wren@example.com", Role: "owner"},
			{UserID: "usr_2", DisplayName: "Ciara Editor", Email: "ciara@example.com", Role: "editor", CanonRole: "editor"},
			{UserID: "usr_3", DisplayName: "Dara Reader", Email: "dara@example.com", Role: "reader"}}
		d.Result = grantWords["not_canon_owner"]
		d.SavedText = "Ciara Editor is on the project."
	}
	return d
}

func canonNewFixture(errs bool) canonNewData {
	d := canonNewData{CSRF: "tok_writer", Values: map[string]string{"kind": "fiction", "starter": "1"}, Errors: map[string]string{},
		Projects: []projects.Project{ownerFixture(fixtureProjects()[0])}}
	if errs {
		d.Values["name"] = " "
		d.Errors["name"] = "Give the Canon a name."
		d.Errors["form"] = "Something went wrong."
	}
	return d
}

func canonPurgeFixture(withError bool) canonPurgeData {
	c := canonFixture("owner")
	c.Trashed = true
	d := canonPurgeData{C: c, CSRF: "tok_writer", Detail: canons.Detail{Canon: c, HiddenProjects: 2,
		Projects: []canons.ProjectUse{{ID: "prj_a", Title: "The Salt Road", Relation: "primary"}, {ID: "prj_d", Title: "Hedgerow", Relation: "reference"}}}}
	if withError {
		d.Error, d.Typed = "The name does not match.", "The Salt"
	}
	return d
}
