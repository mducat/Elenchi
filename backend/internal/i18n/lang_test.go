package i18n

import (
	"context"
	"testing"
)

func TestParse(t *testing.T) {
	for in, want := range map[string]string{
		"":                          EN,
		"fr":                        FR,
		"fr-BE,fr;q=0.9,en;q=0.8":   FR,
		"de-DE,de;q=0.9,fr;q=0.5":   DE,
		"en-GB,fr;q=0.9":            EN,
		"en;q=0.2, FR-ca;q=0.7":     FR,
		"sv, da":                    EN,
		"sv, pt-BR;q=0.5":           PT,
		"fr;q=0, en":                EN,
		"  fr-FR ; q=1 , en ; q=.5": FR,
	} {
		if got := Parse(in); got != want {
			t.Errorf("Parse(%q) = %q, want %q", in, got, want)
		}
	}
	if FromContext(context.Background()) != EN {
		t.Error("default language must be English")
	}
	if FromContext(WithLang(context.Background(), FR)) != FR {
		t.Error("context round trip")
	}
}
