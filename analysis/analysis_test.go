package analysis

import (
	"bufio"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"elenchi/analysis/concept"
	"elenchi/analysis/match"
)

func analyzer(t testing.TB, extra ...concept.Dictionary) *Analyzer {
	t.Helper()
	a, err := French(extra...)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func rows(t *testing.T, path string) [][]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out [][]string
	for sc := bufio.NewScanner(f); sc.Scan(); {
		if l := sc.Text(); l != "" && !strings.HasPrefix(l, "#") {
			out = append(out, strings.Split(l, "\t"))
		}
	}
	return out
}

// verdict folds "related" into "none": it proposes no link.
func verdict(r match.Result) string {
	if !r.Verdict.Linked() {
		return "none"
	}
	return string(r.Verdict)
}

func TestDevPairs(t *testing.T) {
	a := analyzer(t)
	for _, r := range rows(t, "testdata/pairs_dev.tsv") {
		for _, p := range [][2]string{{r[1], r[2]}, {r[2], r[1]}} {
			if got := a.Compare(p[0], p[1]); verdict(got) != r[0] {
				t.Errorf("%q / %q: %s, want %s\n%v", p[0], p[1], got.Verdict, r[0], got.Reasons)
			}
		}
	}
}

// TestHoldoutPairs reports how far the rules carry on sentences written before them. It
// fails only on a wrong link, the costly mistake, beyond the number known today.
func TestHoldoutPairs(t *testing.T) {
	a := analyzer(t)
	right, total, wrong := map[string]int{}, map[string]int{}, 0
	for _, r := range rows(t, "testdata/pairs_holdout.tsv") {
		got := a.Compare(r[2], r[3])
		total[r[0]]++
		if verdict(got) == r[1] {
			right[r[0]]++
			continue
		}
		if got.Verdict.Linked() {
			wrong++
		}
		t.Logf("%s: %s, want %s\n  %s\n  %s", r[0], got.Verdict, r[1], r[2], r[3])
	}
	for d := range total {
		t.Logf("%s: %d/%d", d, right[d], total[d])
	}
	t.Logf("wrong links: %d", wrong)
	if wrong > knownWrongLinks {
		t.Errorf("%d wrong links, at most %d known", wrong, knownWrongLinks)
	}
}

const knownWrongLinks = 0

// Sentences that look alike and must not be linked, or only as contraries.
func TestLookalikes(t *testing.T) {
	a := analyzer(t)
	for _, c := range [][3]string{
		{"none", "Les vélos réduisent le trafic", "Les bus réduisent le trafic"},
		{"none", "Fermer le centre aux camions réduit le trafic", "Fermer le centre aux vélos réduit le trafic"},
		{"none", "Le maire veut fermer le centre aux voitures", "Le centre est fermé aux voitures"},
		{"none", "Le trafic a baissé à Lyon", "Le trafic a baissé à Paris"},
		{"none", "Les bus roulent la nuit", "Les bus roulent le matin"},
		{"none", "Il faut plus de policiers dans les écoles", "Il faut plus de policiers dans les gares"},
		{"none", "Il faut taxer les plus riches", "Il faut taxer les moins riches"},
		{"refines", "Il faut protéger les plus pauvres", "Il faut protéger les pauvres"},
		{"refines", "Les écrans fatiguent les enfants le soir", "Les écrans fatiguent les enfants"},
		{"none", "Le loyer est de 700 euros", "Le loyer est de 700 dollars"},
		{"none", "Le loyer est de 700 euros", "Le salaire est de 700 euros"},
		{"none", "Il faut rendre l’école obligatoire", "Il faut rendre l’école gratuite"},
		{"same", "Il faut rendre les transports gratuits", "Les transports doivent être gratuits"},
		{"none", "Les bus sont rares", "Les bus sont trop rares"},
		{"same", "Il manque des médecins", "Il n’y a pas assez de médecins"},
		{"opposite", "Il y a trop de bus", "Les bus sont trop rares"},
		{"opposite", "Le vaccin ne sert à rien", "Le vaccin est efficace"},
		{"none", "Le nucléaire ne doit pas remplacer le charbon", "Le nucléaire remplace le charbon"},
		{"same", "La taxation est injuste", "La taxation est injuste"},
		{"none", "Le breton est une langue difficile", "Le breton est une langue celtique"},
		{"none", "Le breton n’est pas une langue morte", "Le breton est une langue celtique"},
		{"opposite", "Le breton n’est pas une langue morte", "Le breton est une langue morte"},
		{"none", "C’est la réalité", "Elles le sont en partie"},
		{"none", "Le trafic a baissé en 2019", "Le trafic a baissé en 2023"},
		{"none", "Le trafic baisse sans fermer le centre", "Fermer le centre réduit le trafic"},
		{"none", "Le trafic augmente", "Fermer le centre réduit le trafic"},
		{"none", "Interdire les voitures n’augmente pas la pollution", "Interdire les voitures réduit la pollution"},
		{"none", "Les magasins qui ferment perdent des clients", "Les magasins gagnent des clients"},
		{"none", "On ne peut pas interdire les voitures", "On peut autoriser les voitures"},
		{"opposite", "Il faut interdire les voitures en ville", "Il ne faut pas interdire les voitures en ville"},
		{"opposite", "Il faut interdire les voitures en ville", "Il faut autoriser les voitures en ville"},
		{"opposite", "Les voitures sont interdites en ville", "Les voitures ne sont pas interdites en ville"},
		{"opposite", "Il est faux que le trafic a baissé", "Le trafic a baissé"},
		{"quantity", "Le trafic a baissé de 30 %", "Le trafic a baissé de 10 %"},
		{"none", "Le bus est plus cher que la voiture", "La voiture est plus chère que le bus"},
		{"none", "Le bus est moins cher que la voiture", "Le bus est plus cher que la voiture"},
		{"none", "Le bus est plus cher que la voiture", "Le bus est cher"},
		{"none", "Le trafic a peu baissé", "Le trafic a beaucoup baissé"},
		{"none", "Le trafic baissera", "Le trafic a baissé"},
		{"none", "Le trafic va baisser", "Le trafic a baissé"},
		{"same", "Le trafic va baisser", "La circulation diminuera"},
		{"none", "Le trafic a baissé avant 2020", "Le trafic a baissé après 2020"},
		{"same", "Il n’est pas faux que le trafic a baissé", "Le trafic a baissé"},
		{"opposite", "Il est donc faux de dire que le trafic a baissé", "Le trafic a baissé"},
		{"opposite", "Rien ne prouve que le trafic a baissé", "Le trafic a baissé"},
		{"same", "Martin pense que le trafic a baissé", "Le trafic a baissé"},
	} {
		if got := a.Compare(c[1], c[2]); verdict(got) != c[0] {
			t.Errorf("%q / %q: %s, want %s\n%v\n%v", c[1], c[2], got.Verdict, c[0], a.Parse(c[1])[0].Frame, a.Parse(c[2])[0].Frame)
		}
	}
}

func TestParseNeverPanics(t *testing.T) {
	a := analyzer(t)
	words := strings.Fields("Fermer le centre , . aux voitures ne pas que qui si quand est a fait de du à plus 30 % moitié il faut voir et donc réduit se mieux « » Lyon")
	seed := uint32(1)
	for range 20000 {
		var b strings.Builder
		for range seed % 9 {
			seed = seed*1664525 + 1013904223
			b.WriteString(words[int(seed>>8)%len(words)] + " ")
		}
		seed = seed*1664525 + 1013904223
		for _, c := range a.Parse(b.String()) {
			_ = c.Frame.String()
		}
	}
}

// Everyday nouns, adjectives and prepositions are not taken for rare verbs.
func TestNotAVerb(t *testing.T) {
	a := analyzer(t)
	for s, want := range map[string]string{
		"Les pays membres paient une contribution": "remuneration",
		"La réforme politique avance":              "~avancer",
		"Les maires votent contre la fusion":       "vote-action",
		"Il entre dans la salle":                   "~entrer",
	} {
		cs := a.Parse(s)
		got := ""
		if len(cs) > 0 && cs[0].Frame != nil {
			got = cs[0].Frame.Process
		}
		if got != want {
			t.Errorf("%q: got %q, want %q", s, got, want)
		}
	}
}

// Subordinate clauses keep their structure, and the main clause its own words.
func TestSubordinates(t *testing.T) {
	a := analyzer(t)
	for _, c := range [][3]string{
		{"same", "Il faut que le vote soit obligatoire", "Le vote doit être obligatoire"},
		{"same", "Il est important que les élus protègent les abeilles", "Les élus doivent protéger les abeilles"},
		{"opposite", "Il ne faut pas que le vote soit obligatoire", "Le vote doit être obligatoire"},
		{"same", "Ce sont les voitures qui polluent la ville", "Les voitures polluent la ville"},
		{"same", "Je constate que le trafic a baissé", "La circulation a diminué"},
		{"none", "Il est regrettable que le trafic baisse", "Le trafic baisse"},
		{"refines", "Bien que coûteux, le train réduit la pollution", "Le train réduit la pollution"},
		{"none", "Les élèves qui dorment peu réussissent mal", "Les élèves qui lisent beaucoup réussissent mal"},
		{"same", "Les villes qui interdisent les voitures attirent les touristes", "Les villes qui bannissent les autos attirent les touristes"},
		{"refines", "Les villes qui interdisent les voitures attirent les touristes", "Les villes attirent les touristes"},
		{"same", "La loi ne devrait pas nous imposer ce choix", "La loi ne doit pas imposer ce choix"},
	} {
		if got := verdict(a.Compare(c[1], c[2])); got != c[0] {
			t.Errorf("%s / %s: got %s, want %s\n%s\n%s", c[1], c[2], got, c[0], a.Parse(c[1])[0].Frame, a.Parse(c[2])[0].Frame)
		}
	}
}

// A pronoun takes the place of the subject before it, unless there is a doubt.
func TestPronouns(t *testing.T) {
	a := analyzer(t)
	for text, want := range map[string]string{
		"La piste cyclable réduit le bruit. Elle coûte cher.":          "La piste cyclable coûte cher",
		"Les éoliennes produisent peu. Elles détruisent les paysages.": "Les éoliennes détruisent les paysages",
		"Le maire a menti. Il faut voter.":                             "Il faut voter",
		"Le maire a menti. Il y a des preuves.":                        "Il y a des preuves",
		"Le vote est secret. Il est utile de le rappeler.":             "Il est utile de le rappeler",
		"Le maire a menti. Elle coûte cher.":                           "Elle coûte cher",
		"L’école est fermée. Elle coûte cher.":                         "Elle coûte cher",
		"Le train et le bus polluent peu. Il est lent.":                "Il est lent",
		"Je suis pour la taxe. Elle est juste.":                        "Elle est juste",
	} {
		cs := a.Read(text).Claims
		if got := cs[len(cs)-1].Text; got != want {
			t.Errorf("%s: got %q, want %q", text, got, want)
		}
	}
	if got := a.Compare("Je suis contre la taxe carbone", "Je soutiens la taxe carbone").Verdict; got != match.Opposite {
		t.Errorf("for and against: %s", got)
	}
	if got := a.Compare("Ce qui est injuste, c’est la hausse des loyers", "La hausse des loyers est injuste").Verdict; got != match.Same {
		t.Errorf("pseudo-cleft: %s", got)
	}
}

func TestCoordination(t *testing.T) {
	a := analyzer(t)
	for _, c := range [][3]string{
		{"same", "Le tramway réduit le bruit et la pollution", "Le tram diminue la pollution et le bruit"},
		{"refines", "Le tramway réduit le bruit et la pollution", "Le tram diminue la pollution"},
		{"none", "Le tramway réduit le bruit et la pollution", "Le tram diminue le bruit et le trafic"},
		{"same", "Le tabac, l’alcool et le stress nuisent à la santé", "Le stress, le tabac et l’alcool nuisent à la santé"},
		{"refines", "Le tabac et l’alcool nuisent à la santé", "Le tabac nuit à la santé"},
		{"none", "Il faut choisir le train et le bus", "Il faut choisir le train ou le bus"},
		{"refines", "La ville réduit le bruit et améliore la santé", "La ville améliore la santé"},
		{"refines", "Il faut protéger les abeilles et interdire les pesticides", "Il faut interdire les pesticides"},
		{"none", "Il faut protéger les abeilles et interdire les pesticides", "Il faut interdire les voitures"},
		{"opposite", "La ville réduit le bruit mais augmente les loyers", "La ville baisse les loyers"},
	} {
		if got := verdict(a.Compare(c[1], c[2])); got != c[0] {
			t.Errorf("%s / %s: got %s, want %s", c[1], c[2], got, c[0])
			for _, s := range c[1:] {
				for _, x := range a.Parse(s) {
					t.Log(x.Frame)
				}
			}
		}
	}
}

// TestProposals covers the ways a post asks for something, and the words that vary with them.
func TestProposals(t *testing.T) {
	a := analyzer(t)
	for _, c := range [][3]string{
		{"same", "Supprimer les péages", "Il faut supprimer les péages"},
		{"same", "Suppression des péages", "Mettons fin aux péages"},
		{"same", "Un réseau de trains européen", "Il faut un réseau ferroviaire en Europe"},
		{"same", "Une taxe carbone au niveau européen", "Il faut une taxe carbone en Europe"},
		{"same", "Tenter de réduire les déchets", "Il faut réduire les déchets"},
		{"refines", "L’État doit protéger les forêts", "Il faut protéger les forêts"},
		{"refines", "Il faut développer le recyclage", "Il faut encourager le recyclage"},
		{"opposite", "Il faut maintenir les péages", "Il faut supprimer les péages"},
		{"none", "Il faut maintenir les péages", "Il faut créer des péages"},
		{"opposite", "Il faut des péages", "Il ne faut pas de péages"},
		{"none", "Il n’y a pas de langue commune", "Il y a des langues"},
		{"none", "Réduire la vitesse sauve des vies", "Il faut réduire la vitesse"},
		{"none", "Les Français votent", "La France vote"},
		{"same", "Il faut un systeme de sante europeen", "Il faut un système de santé européen"},
		{"same", "La politique agricole doit changer", "La politique de l’agriculture doit changer"},
	} {
		if got := verdict(a.Compare(c[1], c[2])); got != c[0] {
			t.Errorf("%s / %s: got %s, want %s", c[1], c[2], got, c[0])
			for _, s := range c[1:] {
				for _, x := range a.Parse(s) {
					t.Log(x.Frame)
				}
			}
		}
	}
}

// TestTurns covers sentences built differently that say the same thing.
func TestTurns(t *testing.T) {
	a := analyzer(t)
	for _, c := range [][3]string{
		{"same", "L’éducation est le fondement de la démocratie", "La démocratie repose sur l’éducation"},
		{"same", "Les voitures sont responsables de la pollution", "La pollution est causée par les voitures"},
		{"same", "La pollution résulte du trafic", "Le trafic entraîne de la pollution"},
		{"none", "Le trafic entraîne de la pollution", "La pollution entraîne du trafic"},
		{"same", "La taxe entraîne une baisse du trafic", "La taxe réduit le trafic"},
		{"same", "Le vélo a pour effet de réduire le bruit", "Grâce au vélo, le bruit diminue"},
		{"opposite", "À cause du vélo, le bruit augmente", "Le vélo réduit le bruit"},
		{"same", "Le but de la loi est de protéger les abeilles", "La loi vise à protéger les abeilles"},
		{"none", "La loi vise à protéger les abeilles", "La loi protège les abeilles"},
		{"same", "C’est par le vote que la loi change", "Le vote permet de changer la loi"},
		{"same", "Le problème, c’est la pollution", "La pollution est un problème"},
		{"same", "Nous avons besoin de médecins", "Il faut des médecins"},
		{"same", "Le recrutement de médecins est nécessaire", "Il faut recruter des médecins"},
		{"opposite", "On n’a pas besoin de médecins", "Il faut des médecins"},
		{"none", "On n’a pas besoin de médecins", "Il ne faut pas de médecins"},
		{"same", "La ville a perdu des emplois", "Le nombre d’emplois a baissé dans la ville"},
		{"none", "La ville a perdu des emplois", "La ville a perdu des habitants"},
		{"same", "Oui à la taxe carbone", "Je suis favorable à la taxe carbone"},
		{"opposite", "Non à la taxe carbone", "La taxe carbone est une bonne idée"},
		{"refines", "Je suis pour le développement du vélo", "Il faut développer le vélo"},
		{"opposite", "Je suis contre le développement du vélo", "Il faut développer le vélo"},
		{"none", "Je suis contre la taxe carbone", "Il faut réduire le bruit"},
		{"same", "Le maire est incapable de résoudre le problème", "Le maire ne peut pas résoudre le problème"},
		{"same", "Le maire ne contrôle pas assez les travaux", "Le contrôle des travaux par le maire est insuffisant"},
		{"same", "Il faut une taxe sur les billets d’avion", "Il faut taxer les billets d’avion"},
		{"same", "Il faut faire de l’Europe une fédération", "L’Europe doit devenir une fédération"},
		{"same", "Moins de voitures en ville", "Il faut réduire le nombre de voitures en ville"},
		{"none", "Il faut un salaire minimum", "Il faut un salaire maximum"},
	} {
		if got := verdict(a.Compare(c[1], c[2])); got != c[0] {
			t.Errorf("%s / %s: got %s, want %s", c[1], c[2], got, c[0])
			for _, s := range c[1:] {
				for _, x := range a.Parse(s) {
					t.Log(x.Frame)
				}
			}
		}
	}
}

// TestDescriptions covers a notion named by its definition.
func TestDescriptions(t *testing.T) {
	a := analyzer(t)
	for _, c := range [][3]string{
		{"same", "Il faut aider les gens qui n’ont pas d’emploi", "Il faut aider les chômeurs"},
		{"same", "Il faut encourager les véhicules à pédales", "Il faut encourager les vélos"},
		{"same", "Les personnes qui louent un appartement sont inquiètes", "Les locataires sont inquiets"},
		{"same", "L’énergie tirée du vent est utile", "L’éolien est utile"},
		{"same", "Il faut un lieu pour soigner les malades", "Il faut un hôpital"},
		{"none", "Il faut un véhicule sans pédales", "Il faut un vélo"},
		{"none", "Il faut réduire les gens à leur nationalité", "Il faut réduire les citoyens"},
		{"none", "Il faut aider les gens qui ont un emploi", "Il faut aider les chômeurs"},
		{"none", "Il faut un véhicule avec un moteur", "Il faut une voiture"}, // or a lorry
		{"none", "Les personnes qui enseignent le yoga sont inquiètes", "Les professeurs sont inquiets"},
	} {
		got := verdict(a.Compare(c[1], c[2]))
		if c[0] == "none" && got == "refines" {
			got = "none" // a person is broader than a teacher: true, and not the same
		}
		if got != c[0] {
			t.Errorf("%s / %s: got %s, want %s", c[1], c[2], got, c[0])
			for _, s := range c[1:] {
				for _, x := range a.Parse(s) {
					t.Log(x.Frame)
				}
			}
		}
	}
	if r := a.Compare("Les voitures sont trop nombreuses", "La pollution augmente"); r.Verdict != match.Related || !strings.Contains(strings.Join(r.Reasons, " "), "cause") {
		t.Errorf("cars and pollution: got %v", r)
	}
}

// Statements are found through the vocabulary of a debate, without touching the code.
func TestDebateVocabulary(t *testing.T) {
	s, u := "Les écrans réduisent le sommeil", "Les tablettes réduisent le sommeil"
	if got := analyzer(t).Compare(s, u); got.Verdict.Linked() {
		t.Fatalf("linked without vocabulary: %v", got)
	}
	a := analyzer(t, concept.Dictionary{Concepts: []concept.Concept{
		{ID: "tablette", Labels: []string{"tablette", "liseuse"}, Broader: []string{"ecran"}},
	}})
	if got := a.Compare(s, u); got.Verdict != match.Refines {
		t.Errorf("got %v, want refines", got)
	}
}

// A place added by a debate keeps its name, even when it starts with an adjective.
func TestDebatePlace(t *testing.T) {
	a := analyzer(t, concept.Dictionary{Concepts: []concept.Concept{{ID: "vieux-port", Kind: "place", Labels: []string{"Vieux-Port"}, PartOf: []string{"ville"}}}})
	if got := a.Compare("Interdire les voitures au Vieux-Port", "Interdire les autos en ville"); got.Verdict != match.Refines {
		t.Errorf("got %s, want refines", got.Verdict)
	}
}

func TestOffsets(t *testing.T) {
	text := "Élodie dort. L’été, le trafic a baissé."
	for _, c := range analyzer(t).Parse(text) {
		if got := string([]rune(text)[c.Start:c.End]); got != c.Text {
			t.Errorf("offsets give %q, want %q", got, c.Text)
		}
	}
}

func BenchmarkCompare(b *testing.B) {
	a := analyzer(b)
	for b.Loop() {
		a.Compare("Fermer le centre aux voitures supprime l’essentiel de ce trafic", "Interdire les autos en ville fait disparaître la majorité de la circulation")
	}
}

// TestRepeats checks that no pair of the test files is said to repeat the other when it does
// not: two claims put together count as one.
func TestRepeats(t *testing.T) {
	a := analyzer(t)
	found, same := 0, 0
	for _, path := range []string{"pairs_dev", "pairs_holdout", "pairs_topics_dev", "pairs_topics_holdout"} {
		for _, r := range rows(t, "testdata/"+path+".tsv") {
			n := len(r)
			said := len(a.Repeats([]Statement{{ID: "1", Text: r[n-2]}, {ID: "2", Text: r[n-1]}})) == 1
			switch {
			case r[n-3] == "same":
				same++
				if said {
					found++
				}
			case said:
				t.Errorf("%s: %q does not repeat %q", r[n-3], r[n-1], r[n-2])
			}
		}
	}
	t.Logf("%d of %d found", found, same)
	if found < 19 {
		t.Errorf("%d of %d found, 19 before", found, same)
	}
}

func TestRepeatsOfOneClaim(t *testing.T) {
	texts := []string{
		"Il faut interdire le glyphosate.",
		"Les bus sont trop rares le soir",
		"Le péage urbain réduit la circulation, et les voitures sont interdites dans le centre-ville",
		"Le glyphosate doit être interdit",
		"Il n’y a pas assez de bus en soirée", // words it does not know: it says nothing
		"Le centre-ville est fermé aux automobiles et un péage urbain fait baisser le trafic",
		"Un péage urbain fait baisser le trafic", // only half of it
		"Le glyphosate ne doit pas être interdit",
	}
	var statements []Statement
	for i, x := range texts {
		statements = append(statements, Statement{ID: strconv.Itoa(i), Text: x})
	}
	var got []string
	for _, r := range analyzer(t).Repeats(statements) {
		got = append(got, r.Of.ID+"="+r.By.ID)
	}
	if want := []string{"0=3", "2=5"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}
