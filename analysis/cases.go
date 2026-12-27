package analysis

import (
	"regexp"
	"strings"
)

// nations are the adjectives of the countries that debates take as examples.
const nations = `(?:allemande?s?|américaine?s?|anglaise?s?|belges?|britanniques?|canadien(?:ne)?s?|chinoise?s?|danoise?s?|espagnole?s?|finlandaise?s?|français(?:es?)?|grecs?|grecques?|indien(?:ne)?s?|irlandaise?s?|islandaise?s?|italien(?:ne)?s?|japonaise?s?|néerlandaise?s?|norvégien(?:ne)?s?|polonaise?s?|portugaise?s?|russes?|suédoise?s?|suisses?)`

// countries leaves out France: these debates are in French, and mostly about it.
const countries = `(?:Afrique du Sud|Algérie|Allemagne|Angleterre|Argentine|Australie|Autriche|Belgique|Brésil|Bulgarie|Canada|Chili|Chine|Colombie|Corée du Sud|Croatie|Danemark|Écosse|Égypte|Espagne|Estonie|États-Unis|Finlande|Grèce|Hongrie|Inde|Indonésie|Irlande|Islande|Italie|Japon|Kenya|Lettonie|Lituanie|Luxembourg|Maroc|Mexique|Nigeria|Norvège|Nouvelle-Zélande|Pays-Bas|Pérou|Pologne|Portugal|Roumanie|Royaume-Uni|Russie|Rwanda|Sénégal|Slovaquie|Slovénie|Suède|Suisse|Tchéquie|Tunisie|Turquie|Ukraine|Uruguay|Viêt Nam)`

var (
	// A name of its own, past the first word: "Suède", "États-Unis", "New York". Not an acronym.
	caseName = `\p{Lu}[\p{L}]*\p{Ll}[\p{L}'’-]*`
	// "En Suède, …", "À New York, …", "Au Royaume-Uni, …", "Au pays de Galles, …"
	opensCase = regexp.MustCompile(`^(?:En|Au|Aux|À|Dans (?:le|la|les|l['’])) ?(?:(?:pays|canton|royaume|comté|province|ville) (?:de |du |des |d['’])(?:la |l['’])?)?` + caseName)
	// "À ma connaissance, l'Allemagne limite …": a country, whatever it does, after a few words.
	countryCase = regexp.MustCompile(`^[^,]{3,40}, ((?:la |le |les |l['’])` + countries + `)(?:$|\P{L})`)
	// "La Suède a supprimé …", "Le Royaume-Uni montre …": a country, or whoever did it, not "L'État doit …".
	actsCase = regexp.MustCompile(`^((?:La |Le |Les |L['’])?` + caseName + `(?:[ -]` + caseName + `)*)(?: et (?:la |le |les |l['’])?` + caseName + `)?(?:, [^,:;.]{1,40},)? (?:a|ont|avait|avaient|montre|montrent|prouve|prouvent|suggère|suggèrent)(?:$|\P{L})`)
	// "comme en Alaska", "comme à Pontevedra", "comme les 55 % du Japon", "comme celui que l'Allemagne …"
	likeCase = regexp.MustCompile(`(?:^|\P{L})(comme (?:(?:en|à|au|aux|dans (?:le|la|les)) |\pL+ (?:\d[\d ,]* ?%? )?(?:de |du |des |d['’]|que )?(?:la |le |les |l['’])?|\pL+ )?` + caseName + `)`)
	// "l'exemple allemand", "le cas de Vienne"
	namedCase = regexp.MustCompile(`(?:^|\P{L})((?:[Ll]['’]exemple|[Ll]e cas|[Ll]e précédent) (?:(?:de la |de l['’]|du |des |de |d['’])` + caseName + `|` + nations + `))(?:$|\P{L})`)
	// "L'impôt suisse …"
	nation = regexp.MustCompile(`^((?:La |Le |Les |L['’])\pL+ (?:de sortie |successoral |sur la fortune )?` + nations + `)(?:$|\P{L})`)
	// Capitalised, and yet no case that somebody could look into.
	noCase = regexp.MustCompile(`^(?:États?|Dieu|Terre|Lune|Soleil|Internet|Constitution|Parlement|Histoire|Homme|Nature|Bible|Qui|Quiconque|On|Il|Elle|Ils|Elles|Nul|Cela|Ceux|Celui|Celle)$`)
)

// Case gives the words by which a claim rests on a real case, "comme en Alaska" or "La Suède": what holds there may
// not hold elsewhere. It is empty when the claim names none, or when it cannot tell.
func (a *Analyzer) Case(claim string) string {
	claim = strings.TrimSpace(claim)
	for _, part := range halves.Split(claim, -1) {
		if at := opensCase.FindString(part); at != "" && a.names(at) {
			return trimName(part, at)
		}
		if m := countryCase.FindStringSubmatch(part); m != nil {
			return m[1]
		}
		if m := actsCase.FindStringSubmatch(part); m != nil && a.names(m[1]) {
			return m[1]
		}
	}
	for _, re := range []*regexp.Regexp{likeCase, namedCase, nation} {
		if m := re.FindStringSubmatch(claim); m != nil && (re != likeCase || a.names(m[1])) {
			return m[1]
		}
	}
	return ""
}

var (
	halves   = regexp.MustCompile(`[:;] `)
	lastName = regexp.MustCompile(caseName + `$`)
	moreName = regexp.MustCompile(`^(?: ` + caseName + `)+`)
)

// names tells whether the last word is a name, and not an ordinary word that opens a sentence.
func (a *Analyzer) names(words string) bool {
	last := lastName.FindString(words)
	if last == "" || noCase.MatchString(last) {
		return false
	}
	return strings.ContainsAny(words, " '’") || len(a.lexicon.Lookup(strings.ToLower(last))) == 0
}

// trimName adds what follows a name when it belongs to it: "À New York".
func trimName(text, at string) string {
	return at + moreName.FindString(text[len(at):])
}
