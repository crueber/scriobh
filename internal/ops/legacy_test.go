package ops

import (
	"reflect"
	"testing"
)

type legacyRef struct {
	TargetCanonID string `json:"target_canon_id"`
	N             any    `json:"n"`
}

type legacyIn struct {
	ID      string         `path:"id" json:"-"`
	CanonID string         `json:"canon_id"`
	Name    string         `json:"name"`
	Body    string         `json:"body"`
	Items   []legacyRef    `json:"items"`
	Fields  map[string]any `json:"fields"`
}

func TestRewriteLegacyFields(t *testing.T) {
	in := reflect.TypeOf(legacyIn{})
	for _, tc := range []struct{ in, want string }{
		{`{"compendium_id":"cmp_1"}`, `{"canon_id":"cmp_1"}`},
		{`{"items":[{"target_compendium_id":"cmp_2","n":12345678901234567890}]}`, `{"items":[{"n":12345678901234567890,"target_canon_id":"cmp_2"}]}`},
		{`{"compendium_id":"old","canon_id":"new"}`, `{"canon_id":"new"}`},
		// A key the input does not declare is left for the decoder to refuse, and a free-form map is never looked into.
		{`{"compendium_page":3}`, `{"compendium_page":3}`},
		{`{"compendium_id":"cmp_1","fields":{"compendium_id":"theirs"}}`, `{"canon_id":"cmp_1","fields":{"compendium_id":"theirs"}}`},
		// Values are never touched, and a body that only mentions the word is returned as it came.
		{`{"name":"A compendium of \"compendium\": things"}`, `{"name":"A compendium of \"compendium\": things"}`},
		{`{"body":"x <b>"}`, `{"body":"x <b>"}`},
		{`not json "compendium_id":`, `not json "compendium_id":`},
	} {
		if got := string(RewriteLegacyFields([]byte(tc.in), in)); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.in, got, tc.want)
		}
	}
}
