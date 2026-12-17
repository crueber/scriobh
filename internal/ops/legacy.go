package ops

import (
	"bytes"
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
)

// The Compendium was renamed the Canon in v3.0 (docs/OPEN-QUESTIONS.md, "The Canon rename"). For that one release
// the old op names, input field names and API paths are still understood, on every surface: they are rewritten to
// the new ones before anything else looks at them, so authorization, validation and the Authz sweep see only the new
// op. Outputs carry only the new names. Everything here is removed in the release after v3.0, except the redirects
// of old page addresses (internal/server), which stay because a link to one can sit in someone's Markdown.

// legacyKey finds an object key that holds the old name. Keys are lower case; an escaped quote inside a string
// value (\"compendium\":) does not match.
var legacyKey = regexp.MustCompile(`"[a-z_]*compendium[a-z_]*"\s*:`)

var legacyCanon = strings.NewReplacer("Compendiums", "Canons", "compendiums", "canons", "Compendium", "Canon", "compendium", "canon")

// HasLegacyCanon reports whether s holds the Compendium's old name.
func HasLegacyCanon(s string) bool { return strings.Contains(strings.ToLower(s), "compendium") }

// LegacyCanon is s with the Compendium's old name replaced by the Canon's.
func LegacyCanon(s string) string { return legacyCanon.Replace(s) }

// RewriteLegacyFields renames the object keys of a JSON input that hold the old name (compendium_id becomes
// canon_id), but only where the new name is a field the input type t declares, at any depth of its structs and
// slices of structs. A free-form map (an entity's custom fields, say) is never looked into, and values are never
// touched. A key given under both names keeps the new name's value. Input that does not mention the old name in a
// key, or is not a JSON object, is returned as it is.
func RewriteLegacyFields(raw []byte, t reflect.Type) []byte {
	if !legacyKey.Match(raw) {
		return raw // the common case, and a manuscript that only mentions the word: no decoding
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber() // numbers come back exactly as they were sent
	var v any
	if err := dec.Decode(&v); err != nil || dec.More() {
		return raw
	}
	changed := false
	renameKeys(v, t, &changed)
	if !changed {
		return raw
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return raw
	}
	return bytes.TrimRight(buf.Bytes(), "\n")
}

// LegacyName is the name an input key that holds the old name has now, when that name is one of known.
func LegacyName(key string, known func(string) bool) (string, bool) {
	if !HasLegacyCanon(key) {
		return "", false
	}
	nk := LegacyCanon(key)
	return nk, known(nk)
}

func renameKeys(v any, t reflect.Type, changed *bool) {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil {
		return
	}
	switch x := v.(type) {
	case map[string]any:
		if t.Kind() != reflect.Struct {
			return // a map field: its keys are the caller's own
		}
		fields := jsonFields(t)
		for k, val := range x {
			if nk, ok := LegacyName(k, func(n string) bool { _, ok := fields[n]; return ok }); ok {
				delete(x, k)
				*changed = true
				if _, both := x[nk]; !both {
					x[nk] = val
				}
			}
		}
		for k, val := range x {
			if ft, ok := fields[k]; ok {
				renameKeys(val, ft, changed)
			}
		}
	case []any:
		if t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
			for _, e := range x {
				renameKeys(e, t.Elem(), changed)
			}
		}
	}
}

// jsonFields maps the JSON names of a struct's fields, embedded structs included, to their types.
func jsonFields(t reflect.Type) map[string]reflect.Type {
	out := map[string]reflect.Type{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		if f.Anonymous && name == "" {
			et := f.Type
			if et.Kind() == reflect.Pointer {
				et = et.Elem()
			}
			if et.Kind() == reflect.Struct {
				for k, v := range jsonFields(et) {
					out[k] = v
				}
			}
			continue
		}
		if !f.IsExported() {
			continue
		}
		if name == "" {
			name = f.Name
		}
		out[name] = f.Type
	}
	return out
}
