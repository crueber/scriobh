package server

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/crueber/scriobh/internal/domain/account"
	"github.com/crueber/scriobh/internal/i18n"
	"github.com/crueber/scriobh/internal/ops"
)

// Settings: the person's profile, their preferences, and their sessions. Every
// change goes through the account ops; the forms post normally and the server
// redirects back, so the page needs no script (a choice of theme or density
// previews at once when script is available).

type opt struct{ Value, Label string }

// selectField is one <select> of the preferences form.
type selectField struct {
	Name, Label, Hint, Live string
	Options                 []opt
	Current                 string
}

type checkField struct {
	Name, Label, Hint string
	On                bool
}

type sessionRow struct {
	ID, Agent, When string
	Current         bool
}

// themeOpt is one theme of the picker.
type themeOpt struct {
	ID, Label, Sw string // Sw names the swatch in the stylesheet
	Checked       bool
}

func themeOpts(scheme, current string) []themeOpt {
	var out []themeOpt
	for _, t := range themesOf(scheme) {
		out = append(out, themeOpt{t.ID, t.Label, themeSwatch(t), t.ID == current})
	}
	return out
}

type settingsData struct {
	Part                    string // which word of Settings the page is: account, appearance, writing, studio, mail, agents, desktop
	LightThemes, DarkThemes []themeOpt
	Profile                 account.Profile
	Locales                 []opt
	Look                    []selectField
	Type                    []selectField // font, size, line length and line height, on Appearance
	Editor                  []selectField // what the Writing word adds: when to save
	Checks                  []checkField
	Zones                   []string // suggestions for the time zone box; the op accepts any IANA name
	Sessions                []sessionRow
	Backups                 *backupsView // administrators only
	Prefs                   editorPrefs
	CSRF                    string
	Saved                   string // which section was just saved
	Error                   string // a message from an op, with Field naming the control
	Field                   string
	Others                  int
	// API keys (keys_ui.go)
	CanKeys     bool
	Keys        []keyRow
	KeyProjects []opt
	NewSecret   string // shown once, on the page that answers the create form
	NewKeyName  string
	// the Kindle address and the email digest (mailui.go)
	Mail *mailAccount
	// the progress email and the nudges of the Writing Studio (studioui.go)
	Studio *stSettings
}

func opts(pairs ...string) []opt {
	out := make([]opt, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, opt{pairs[i], pairs[i+1]})
	}
	return out
}

func rangeOpts(lo, hi, step int, suffix string) []opt {
	var out []opt
	for n := lo; n <= hi; n += step {
		out = append(out, opt{strconv.Itoa(n), strconv.Itoa(n) + suffix})
	}
	return out
}

func lineHeightOpts() []opt {
	var out []opt
	for h := 140; h <= 190; h += 5 {
		v := strconv.Itoa(h/100) + "." + strconv.Itoa(h%100/10) + strconv.Itoa(h%10)
		v = strings.TrimSuffix(v, "0")
		out = append(out, opt{v, v})
	}
	return out
}

// settingsParts are the words of Settings, in the order the side list gives them. Each is its own page under /settings
// (the first is /settings itself); the partner (/settings/ai) and the connect page (/settings/mcp) are their own pages too.
var settingsParts = map[string]bool{"account": true, "appearance": true, "writing": true, "studio": true, "mail": true, "agents": true, "desktop": true}

// postedPart is the word a form was posted from, so an answer or an error comes back to the same page. Anything that
// is not one of the words is the Account page.
func postedPart(r *http.Request, dflt string) string {
	if p := r.PostFormValue("part"); settingsParts[p] {
		return p
	}
	return dflt
}

// settingsPath is the address of a word of Settings.
func settingsPath(part string) string {
	if part == "" || part == "account" {
		return "/settings"
	}
	return "/settings/" + part
}

func (s *Server) settingsView(r *http.Request, part string) (settingsData, error) {
	p := s.principal(r)
	po, err := s.Reg.Call(r.Context(), p, "profile.get", account.EmptyIn{})
	if err != nil {
		return settingsData{}, err
	}
	pr, err := s.Reg.Call(r.Context(), p, "prefs.get", account.EmptyIn{})
	if err != nil {
		return settingsData{}, err
	}
	so, err := s.Reg.Call(r.Context(), p, "session.list", account.EmptyIn{})
	if err != nil {
		return settingsData{}, err
	}
	pv := pr.(account.PrefsOut).Items
	d := settingsData{Part: part, Profile: po.(account.ProfileItem).Item, CSRF: authFrom(r.Context()).CSRF, Prefs: editorPrefsFrom(pv)}
	for _, l := range account.Locales {
		d.Locales = append(d.Locales, opt{l, localeName(l)})
	}
	d.LightThemes, d.DarkThemes = themeOpts("light", pv["theme_light"]), themeOpts("dark", pv["theme_dark"])
	d.Look = []selectField{
		{Name: "theme", Label: "Colour mode", Live: "theme", Current: pv["theme"], Hint: "Follow the system, or always light or dark.",
			Options: opts("system", "Follow the system", "light", "Light", "dark", "Dark")},
		{Name: "density", Label: "Density", Live: "density", Current: pv["density"], Hint: "Spacing only; type size does not change.",
			Options: opts("comfortable", "Comfortable", "compact", "Compact", "spacious", "Spacious")},
		{Name: "reduced_motion", Label: "Reduced motion", Live: "motion", Current: pv["reduced_motion"], Hint: "Follow the system, or turn motion off or on here.",
			Options: opts("system", "Follow the system", "on", "Reduce motion", "off", "Allow motion")},
	}
	lang := selectField{Name: "language", Label: "Interface language", Current: pv["language"], Hint: i18n.Default.T(pv["language"], "lang.note")}
	for _, l := range i18n.Default.Locales() {
		if l.Test && !s.testLocales() { // the pseudo-locales are for developers
			continue
		}
		lang.Options = append(lang.Options, opt{l.Tag, l.Name})
	}
	d.Look = append(d.Look, lang)
	d.Type = []selectField{
		{Name: "editor_font", Label: "Font", Current: pv["editor_font"], Options: opts("serif", "Serif (Newsreader)", "sans", "Sans (Instrument Sans)", "mono", "Mono (IBM Plex Mono)")},
		{Name: "editor_size", Label: "Size", Current: pv["editor_size"], Options: rangeOpts(16, 24, 1, " px")},
		{Name: "editor_measure", Label: "Line length", Current: pv["editor_measure"], Hint: "Characters per line.",
			Options: append(rangeOpts(52, 82, 2, " characters"), opt{"full", "Full width"})},
		{Name: "editor_line_height", Label: "Line height", Current: pv["editor_line_height"], Options: lineHeightOpts()},
	}
	d.Editor = []selectField{
		{Name: "autosave_ms", Label: "Save after", Current: pv["autosave_ms"], Hint: "How long to wait after you stop typing.",
			Options: opts("300", "0.3 seconds", "500", "0.5 seconds", "700", "0.7 seconds", "1000", "1 second", "2000", "2 seconds", "5000", "5 seconds")},
	}
	d.Checks = []checkField{
		{Name: "show_word_count", Label: "Show word and character counts", Hint: "The chapter's words in the writing page's top bar, and the book and today in its menu.", On: pv["show_word_count"] == "true"},
		{Name: "typewriter", Label: "Typewriter scrolling", Hint: "Keep the line you are writing in the middle of the screen.", On: pv["typewriter"] == "true"},
		{Name: "focus_dim", Label: "Dim the other paragraphs", Hint: "Only the paragraph you are in stays at full strength.", On: pv["focus_dim"] == "true"},
	}
	d.Zones = commonZones
	loc, err := time.LoadLocation(d.Profile.Timezone)
	if err != nil || d.Profile.Timezone == "" {
		loc = time.UTC
	}
	for _, x := range so.(account.SessionsOut).Items {
		d.Sessions = append(d.Sessions, sessionRow{ID: x.ID, Agent: friendlyAgent(x.UserAgent), Current: x.Current, When: sessionWhen(x.LastSeenAt, loc)})
		if !x.Current {
			d.Others++
		}
	}
	// the parts that read other ops (and the one-shot answers of their forms) are read only for the page that shows them
	switch part {
	case "agents":
		s.keysView(r, &d)
	case "mail":
		d.Mail = s.mailAccountView(r)
	case "studio":
		d.Studio = s.stSettingsView(r)
	}
	return d, nil
}

func localeName(l string) string {
	switch l {
	case "en":
		return "English"
	case "ga":
		return "Gaeilge"
	case "fr":
		return "Français"
	case "de":
		return "Deutsch"
	case "es":
		return "Español"
	case "it":
		return "Italiano"
	case "pt":
		return "Português"
	case "nl":
		return "Nederlands"
	}
	return l
}

// friendlyAgent names the browser and system from a User-Agent string, roughly.
func friendlyAgent(ua string) string {
	br := "Browser"
	switch {
	case strings.Contains(ua, "Firefox/"):
		br = "Firefox"
	case strings.Contains(ua, "Edg/"):
		br = "Edge"
	case strings.Contains(ua, "Chrome/"), strings.Contains(ua, "Chromium/"):
		br = "Chrome"
	case strings.Contains(ua, "Safari/"):
		br = "Safari"
	}
	os := ""
	switch {
	case strings.Contains(ua, "iPhone"), strings.Contains(ua, "iPad"):
		os = "iOS"
	case strings.Contains(ua, "Android"):
		os = "Android"
	case strings.Contains(ua, "Mac OS X"), strings.Contains(ua, "Macintosh"):
		os = "macOS"
	case strings.Contains(ua, "Windows"):
		os = "Windows"
	case strings.Contains(ua, "Linux"):
		os = "Linux"
	}
	if ua == "" {
		return "Unknown device"
	}
	if os != "" {
		return br + " on " + os
	}
	return br
}

// sessionWhen writes a time in the person's own zone (their profile's), not the server's.
func sessionWhen(ts string, loc *time.Location) string {
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return ts
	}
	return "Last used " + t.In(loc).Format("2 Jan 2006, 15:04")
}

// commonZones are offered as suggestions; any name time.LoadLocation knows is accepted.
var commonZones = []string{"UTC", "Europe/Dublin", "Europe/London", "Europe/Lisbon", "Europe/Paris", "Europe/Berlin", "Europe/Madrid", "Europe/Rome", "Europe/Amsterdam",
	"Europe/Brussels", "Europe/Zurich", "Europe/Vienna", "Europe/Stockholm", "Europe/Oslo", "Europe/Copenhagen", "Europe/Helsinki", "Europe/Warsaw", "Europe/Prague",
	"Europe/Athens", "Europe/Istanbul", "Europe/Kyiv", "Europe/Moscow", "Africa/Cairo", "Africa/Lagos", "Africa/Nairobi", "Africa/Johannesburg", "Asia/Dubai",
	"Asia/Tehran", "Asia/Karachi", "Asia/Kolkata", "Asia/Dhaka", "Asia/Bangkok", "Asia/Jakarta", "Asia/Singapore", "Asia/Hong_Kong", "Asia/Shanghai", "Asia/Manila",
	"Asia/Seoul", "Asia/Tokyo", "Australia/Perth", "Australia/Adelaide", "Australia/Sydney", "Australia/Melbourne", "Pacific/Auckland", "Pacific/Honolulu",
	"America/Anchorage", "America/Los_Angeles", "America/Vancouver", "America/Denver", "America/Phoenix", "America/Chicago", "America/Mexico_City", "America/Toronto",
	"America/New_York", "America/Halifax", "America/St_Johns", "America/Bogota", "America/Lima", "America/Santiago", "America/Argentina/Buenos_Aires", "America/Sao_Paulo"}

// settingsPage is the handler of one word of Settings. Every one is the person's own: the principal must be signed in, and
// nothing on it names another person or a project. The Desktop word exists only in the desktop app.
func (s *Server) settingsPage(part string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.principal(r).Authenticated() {
			s.fail(w, r, ops.Unauthenticated())
			return
		}
		if part == "desktop" && !s.Cfg.Desktop {
			s.fail(w, r, ops.NotFound("page"))
			return
		}
		d, err := s.settingsView(r, part)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		d.Saved = r.URL.Query().Get("saved")
		s.render(w, r, http.StatusOK, "settings", s.settingsFrame(r, part, d))
	}
}

func settingsTitle(part string) string {
	switch part {
	case "appearance":
		return "Appearance"
	case "writing":
		return "Writing"
	case "studio":
		return "Studio settings"
	case "mail":
		return "Mail"
	case "agents":
		return "Agents and keys"
	case "desktop":
		return "Desktop"
	}
	return "Account"
}

func (s *Server) settingsFail(w http.ResponseWriter, r *http.Request, err error) {
	s.settingsFailOn(w, r, err, "account")
}

// settingsFailOn answers a refused form on the page it was posted from, with the refusal beside the field.
// settingsFrame is the page of a word of Settings. Appearance draws the theme swatches, so it always takes the named themes' sheet.
func (s *Server) settingsFrame(r *http.Request, part string, d settingsData) Page {
	p := s.page(r, settingsTitle(part), d)
	p.Swatches = part == "appearance"
	return p
}

func (s *Server) settingsFailOn(w http.ResponseWriter, r *http.Request, err error, dflt string) {
	e := ops.AsError(err)
	if e.Code != ops.CodeInvalid {
		s.fail(w, r, err)
		return
	}
	part := postedPart(r, dflt)
	d, verr := s.settingsView(r, part)
	if verr != nil {
		s.fail(w, r, verr)
		return
	}
	d.Error, d.Field = e.Message, e.Field
	s.render(w, r, http.StatusUnprocessableEntity, "settings", s.settingsFrame(r, part, d))
}

func (s *Server) uiSettingsPrefs(w http.ResponseWriter, r *http.Request) {
	items := map[string]string{}
	for _, k := range []string{"theme", "theme_light", "theme_dark", "density", "reduced_motion", "editor_font", "editor_size", "editor_measure", "editor_line_height", "autosave_ms", "language"} {
		if v := r.PostFormValue(k); v != "" {
			items[k] = v
		}
	}
	// A checkbox is absent when off, so each posts a hidden "false" first.
	for _, k := range []string{"show_word_count", "typewriter", "focus_dim"} {
		if v := r.PostForm[k]; len(v) > 0 {
			items[k] = v[len(v)-1]
		}
	}
	part := postedPart(r, "appearance")
	if len(items) == 0 {
		http.Redirect(w, r, settingsPath(part), http.StatusSeeOther)
		return
	}
	if _, err := s.Reg.Call(r.Context(), s.principal(r), "prefs.set", account.SetPrefsIn{Items: items}); err != nil {
		s.settingsFailOn(w, r, err, "appearance")
		return
	}
	http.Redirect(w, r, settingsPath(part)+"?saved=prefs", http.StatusSeeOther)
}

func (s *Server) uiSettingsProfile(w http.ResponseWriter, r *http.Request) {
	name, loc, tz := r.PostFormValue("display_name"), r.PostFormValue("locale"), r.PostFormValue("timezone")
	in := account.UpdateIn{DisplayName: &name}
	if loc != "" {
		in.Locale = &loc
	}
	if tz != "" {
		in.Timezone = &tz
	}
	if _, err := s.Reg.Call(r.Context(), s.principal(r), "profile.update", in); err != nil {
		s.settingsFail(w, r, err)
		return
	}
	http.Redirect(w, r, "/settings?saved=profile", http.StatusSeeOther)
}

func (s *Server) uiSessionRevoke(w http.ResponseWriter, r *http.Request) {
	sid := r.PathValue("sid")
	if _, err := s.Reg.Call(r.Context(), s.principal(r), "session.revoke", account.RevokeIn{SID: sid}); err != nil {
		s.fail(w, r, err)
		return
	}
	if authFrom(r.Context()).SessionID == sid {
		s.Sess.ClearCookie(w)
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/settings?saved=sessions", http.StatusSeeOther)
}

func (s *Server) uiSessionsRevokeOthers(w http.ResponseWriter, r *http.Request) {
	if _, err := s.Reg.Call(r.Context(), s.principal(r), "session.revoke_others", account.EmptyIn{}); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/settings?saved=sessions", http.StatusSeeOther)
}
