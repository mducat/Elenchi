package analysis

import (
	"regexp"
	"strings"
)

// The places that arguments cite as real cases, with the adjective that points to each when it has one. The dictionary
// only has those that claims are compared on.
const places = `Afrique du Sud:sud-africain Alaska: Algérie:algérien Allemagne:allemand Argentine:argentin Australie:australien Autriche:autrichien
Barcelone: Belgique:belge Berlin: Bolivie:bolivien Brésil:brésilien Bulgarie:bulgare Californie:californien Canada:canadien Chili:chilien
Chine:chinois Colombie:colombien Copenhague: Corée du Sud:sud-coréen Costa Rica: Croatie:croate Cuba:cubain Danemark:danois Écosse:écossais Égypte:égyptien
Espagne:espagnol Estonie:estonien États-Unis:américain Finlande:finlandais France:français Grèce:grec Hongrie:hongrois Inde:indien
Indonésie:indonésien Irlande:irlandais Islande:islandais Israël:israélien Italie:italien Japon:japonais Kenya:kényan Lettonie:letton
Lituanie:lituanien Londres: Luxembourg:luxembourgeois Maroc:marocain Mexique:mexicain New York: Nigeria:nigérian Norvège:norvégien
Nouvelle-Zélande:néo-zélandais Paris:parisien Pays-Bas:néerlandais Pologne:polonais Portugal:portugais Québec:québécois
République tchèque:tchèque Roumanie:roumain Royaume-Uni:britannique Russie:russe Rwanda:rwandais Sénégal:sénégalais Singapour:singapourien
Slovaquie:slovaque Slovénie:slovène Stockholm: Suède:suédois Suisse:suisse Taïwan:taïwanais Texas:texan Tunisie:tunisien Turquie:turc
Ukraine:ukrainien Uruguay:uruguayen Venezuela:vénézuélien Vienne: Viêt Nam:vietnamien`

type place struct {
	name string
	said *regexp.Regexp
}

var known = func() (out []place) {
	name := ""
	for _, part := range strings.Fields(places) {
		word, adjective, last := strings.Cut(part, ":")
		if name = strings.TrimSpace(name + " " + word); !last {
			continue
		}
		pattern := `(?:^|[^\pL-])(?:` + strings.ReplaceAll(regexp.QuoteMeta(name), "É", "[ÉE]")
		if adjective != "" {
			pattern += `|` + feminine(adjective) + `s?`
		}
		out = append(out, place{name, regexp.MustCompile(pattern + `)(?:$|[^\pL-])`)})
		name = ""
	}
	return out
}()

// feminine matches an adjective in both genders.
func feminine(a string) string {
	switch {
	case strings.HasSuffix(a, "ien"):
		return a + "(?:ne)?"
	case a == "turc":
		return "tur(?:c|que)"
	case a == "grec":
		return "grec(?:que)?"
	case strings.HasSuffix(a, "e"):
		return a
	case a == "letton":
		return "letton(?:ne)?"
	}
	return a + "e?"
}

// "En français" is about a language.
var language = regexp.MustCompile(`(?i)(?:^|[^\pL])en (?:français|anglais|espagnol|italien|allemand|portugais|russe|chinois|japonais)(?:$|[^\pL])`)

// Places lists the countries, regions and cities that a text names, by their name or by their adjective.
func Places(text string) []string {
	text = language.ReplaceAllString(text, " ")
	var out []string
	for _, p := range known {
		if p.said.MatchString(text) {
			out = append(out, p.name)
		}
	}
	return out
}
