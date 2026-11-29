package i18n

import (
	"errors"
	"sort"
	"testing"
)

// TestCatalogsMatch makes sure every language has exactly the English keys.
func TestCatalogsMatch(t *testing.T) {
	english := keys(Fallback)
	for _, language := range Languages {
		got := keys(language.Code)
		if len(got) != len(english) {
			t.Errorf("%s has %d keys, English has %d", language.Code, len(got), len(english))
		}
		for _, key := range english {
			if T(language.Code, key) == key {
				t.Errorf("%s is missing %q", language.Code, key)
			}
		}
	}
}

// keys returns every key of a language, sorted.
func keys(lang string) []string {
	list := []string{}
	for key := range catalog()[lang] {
		list = append(list, key)
	}
	sort.Strings(list)
	return list
}

// TestMessage checks placeholders, translation and the English Error() text.
func TestMessage(t *testing.T) {
	err := New("error.tooSoon", "seconds", "12")
	if err.Error() != "The server asked to wait 12 s before the next request." {
		t.Fatalf("unexpected English text: %q", err.Error())
	}
	if Localize("tr", err) != "Sunucu bir sonraki istekten önce 12 sn beklenmesini istedi." {
		t.Fatalf("unexpected Turkish text: %q", Localize("tr", err))
	}
	if Localize("de", errors.New("raw")) != "raw" {
		t.Fatal("non-catalog errors must pass through")
	}
}

// TestNormalize checks locale parsing.
func TestNormalize(t *testing.T) {
	cases := map[string]string{"tr_TR.UTF-8": "tr", "de-DE": "de", "C": "", "ja_JP": "", "es": "es", "fr_FR@euro": "fr"}
	for input, want := range cases {
		if got := Normalize(input); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", input, got, want)
		}
	}
}
