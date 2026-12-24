package question

import (
	"os"
	"slices"
	"strings"
	"testing"

	"elenchi/analysis/concept"
	"elenchi/analysis/frame"
	"elenchi/analysis/lexicon"
)

func reader(t *testing.T) *Reader {
	t.Helper()
	lex, err := lexicon.French()
	if err != nil {
		t.Fatal(err)
	}
	g, err := concept.French()
	if err != nil {
		t.Fatal(err)
	}
	return French(lex, frame.NewParser(lex, g).HasVerb)
}

func TestFrenchAnswers(t *testing.T) {
	r := reader(t)
	for q, want := range map[string]string{
		// Yes or no: the answer asked about.
		"Faut-il fermer le centre-ville aux voitures ?":               "Il faut fermer le centre-ville aux voitures",
		"faut il fermer le centre aux voitures":                       "Il faut fermer le centre aux voitures",
		"Faut‑il que l’État intervienne ?":                            "Il faut que l’État intervienne",
		"Doit-on interdire la corrida ?":                              "On doit interdire la corrida",
		"Devrions-nous taxer le carbone ?":                            "Nous devrions taxer le carbone",
		"La taxe carbone est-elle efficace ?":                         "La taxe carbone est efficace",
		"L’UE doit-elle réguler l’intelligence artificielle ?":        "L’UE doit réguler l’intelligence artificielle",
		"Le nucléaire a-t-il un avenir ?":                             "Le nucléaire a un avenir",
		"L'État aurait-il dû intervenir ?":                            "L'État aurait dû intervenir",
		"Est-ce que le nucléaire est sûr ?":                           "Le nucléaire est sûr",
		"Est-ce qu’il faut taxer le kérosène ?":                       "Il faut taxer le kérosène",
		"Est-ce une bonne idée ?":                                     "C'est une bonne idée",
		"Le revenu universel, est-ce une bonne idée ?":                "Le revenu universel, c'est une bonne idée",
		"Est-il vrai que le climat se réchauffe ?":                    "Le climat se réchauffe",
		"Est-il souhaitable de réduire le temps de travail ?":         "Il est souhaitable de réduire le temps de travail",
		"Y a-t-il trop d’impôts en France ?":                          "Il y a trop d’impôts en France",
		"S’agit-il d’un droit ?":                                      "Il s'agit d’un droit",
		"Puis-je refuser un vaccin ?":                                 "Je peux refuser un vaccin",
		"Fermer le centre aux voitures ?":                             "Il faut fermer le centre aux voitures",
		"On ferme le centre aux voitures ?":                           "On ferme le centre aux voitures",
		"En France, peut-on encore parler de laïcité ?":               "En France, on peut encore parler de laïcité",
		"Si le référendum échoue, faut-il en organiser un autre ?":    "Si le référendum échoue, il faut en organiser un autre",
		"Voitures en ville : faut-il les interdire ?":                 "Il faut les interdire",
		"Le centre est pollué. Faut-il le fermer ? Votre avis compte": "Il faut le fermer",
		"Et faut-il vraiment fermer le centre, oui ou non ?":          "Il faut vraiment fermer le centre",
		"Faut-il ou non fermer le centre ?":                           "Il faut fermer le centre",
		"Le rendez-vous médical doit-il être payant ?":                "Le rendez-vous médical doit être payant",
		"Peut-on tuer 1.5 million de poulets par jour ?":              "On peut tuer 1.5 million de poulets par jour",

		// Negated: the same answer.
		"Ne faut-il pas fermer le centre ?":            "Il faut fermer le centre",
		"L’État ne devrait-il pas financer la santé ?": "L’État devrait financer la santé",
		"N’est-ce pas une atteinte à la liberté ?":     "C'est une atteinte à la liberté",
		"Ne faut-il plus construire de centrales ?":    "Il ne faut plus construire de centrales",

		// Alternatives.
		"Faut-il fermer le centre aux voitures ou instaurer un péage ?": "Il faut fermer le centre aux voitures|Il faut instaurer un péage",
		"Faut-il fermer le centre, instaurer un péage ou ne rien changer ?": "Il faut fermer le centre|Il faut instaurer un péage|" +
			"Il ne faut rien changer",
		"Vaut-il mieux fermer le centre ou bien le garder ouvert ?":           "Il vaut mieux fermer le centre|Il vaut mieux le garder ouvert",
		"Faut-il interdire ou taxer les voitures ?":                           "Il faut interdire les voitures|Il faut taxer les voitures",
		"Faut-il un péage à l’entrée ou une fermeture totale ?":               "Il faut un péage à l’entrée|Il faut une fermeture totale",
		"Est-ce une chance ou une menace ?":                                   "C'est une chance|C'est une menace",
		"Faut-il fermer le centre ou faut-il le garder ouvert ?":              "Il faut fermer le centre|Il faut le garder ouvert",
		"Le nucléaire est-il propre ou représente-t-il un danger ?":           "Le nucléaire est propre|Le nucléaire représente un danger",
		"La taxe carbone est-elle juste ou injuste ?":                         "La taxe carbone est juste|La taxe carbone est injuste",
		"Fermer le centre ou instaurer un péage ?":                            "Il faut fermer le centre|Il faut instaurer un péage",
		"Quelle énergie pour demain : le nucléaire ou les renouvelables ?":    "Le nucléaire|Les renouvelables",
		"Doit-on réserver le centre aux bus ou aux vélos ?":                   "On doit réserver le centre aux bus|On doit réserver le centre aux vélos",
		"L’UE doit-elle réguler l’IA ou, au contraire, laisser faire ?":       "L’UE doit réguler l’IA|L’UE doit laisser faire",
		"Est-ce que le nucléaire est une chance ou est-ce que c’est risqué ?": "Le nucléaire est une chance|C’est risqué",

		"Faut-il croire en Dieu ou à la science ?":          "Il faut croire en Dieu|Il faut croire à la science",
		"Faut-il plus de police ou plus d’éducation ?":      "Il faut plus de police|Il faut plus d’éducation",
		"Le vote doit-il être ouvert à 16 ou 18 ans ?":      "Le vote doit être ouvert à 16 ans|Le vote doit être ouvert à 18 ans",
		"Doit-on passer à PostgreSQL ou rester sur MySQL ?": "On doit passer à PostgreSQL|On doit rester sur MySQL",
		"Doit-on choisir Notre-Dame-des-Landes ou Nantes ?": "On doit choisir Notre-Dame-des-Landes|On doit choisir Nantes",

		// More than two.
		"Doit-on repeindre la salle en bleu, en vert ou en blanc ?": "On doit repeindre la salle en bleu|On doit repeindre la salle en vert|" +
			"On doit repeindre la salle en blanc",
		"Peut-on se réunir à Lyon, Paris ou Lille ?":                        "On peut se réunir à Lyon|On peut se réunir à Paris|On peut se réunir à Lille",
		"Faut-il choisir le bus, le train ou l’avion ?":                     "Il faut choisir le bus|Il faut choisir le train|Il faut choisir l’avion",
		"Le logo doit-il être rouge, bleu ou vert ?":                        "Le logo doit être rouge|Le logo doit être bleu|Le logo doit être vert",
		"Faut-il vendre, louer ou garder la maison ?":                       "Il faut vendre la maison|Il faut louer la maison|Il faut garder la maison",
		"Faut-il fermer le centre, comme à Gand, aux bus ou aux vélos ?":    "Il faut fermer le centre, comme à Gand, aux bus|Il faut fermer le centre, comme à Gand, aux vélos",
		"Faut-il confier l’eau à la commune, à la région ou au privé ?":     "Il faut confier l’eau à la commune|Il faut confier l’eau à la région|Il faut confier l’eau au privé",
		"Faut-il ouvrir la bibliothèque le dimanche, le soir ou les deux ?": "Il faut ouvrir la bibliothèque le dimanche|Il faut ouvrir la bibliothèque le soir",
		"Doit-on, en ville, réserver des voies aux bus ou aux taxis ?":      "On doit, en ville, réserver des voies aux bus|On doit, en ville, réserver des voies aux taxis",
		"Faut-il interdire, faire payer ou laisser entrer les voitures ?":   "Il faut interdire les voitures|Il faut faire payer les voitures|Il faut laisser entrer les voitures",

		// The last one keeps its own words.
		"Faut-il agir ou ne rien faire ?":                 "Il faut agir|Il ne faut rien faire",
		"Faut-il voter ou s’abstenir ?":                   "Il faut voter|Il faut s’abstenir",
		"Faut-il voter ou pas du tout ?":                  "Il faut voter",
		"Vaut-il mieux être propriétaire ou locataire ?":  "Il vaut mieux être propriétaire|Il vaut mieux être locataire",
		"Faut-il réguler ou au contraire laisser faire ?": "Il faut réguler|Il faut laisser faire",

		// The way people talk.
		"On garde l’ancien logo ou on en fait un nouveau ?": "On garde l’ancien logo|On en fait un nouveau",
		"C’est une chance ou c’est une menace ?":            "C’est une chance|C’est une menace",
		"Doit-on lui dire ou elle le sait déjà ?":           "On doit lui dire|Elle le sait déjà",

		// Without a verb of its own.
		"L’IA : chance ou menace ?":                                    "Chance|Menace",
		"Télétravail ou présentiel ?":                                  "Télétravail|Présentiel",
		"Quelle bibliothèque choisir : React, Vue ou Svelte ?":         "React|Vue|Svelte",
		"Voiture électrique ou voiture thermique : laquelle choisir ?": "Voiture électrique|Voiture thermique",
		"Supprimer les notes à l’école : bonne ou mauvaise idée ?":     "Il faut supprimer les notes à l’école",
		"Et si on supprimait les notes à l’école ?":                    "Il faut supprimer les notes à l’école",
		"Et si on les supprimait ?":                                    "Il faut les supprimer",

		// A name before the verb is its subject, a place is not.
		"Dieu existe-t-il ?":                                  "Dieu existe",
		"Existe-t-il une vie après la mort ?":                 "Il existe une vie après la mort",
		"Dans ce cas reste-t-il une solution ?":               "Dans ce cas il reste une solution",
		"Après la guerre, la paix est-elle encore possible ?": "Après la guerre, la paix est encore possible",

		// None named, or not one that can be told apart.
		"Dit-on pain au chocolat ou chocolatine ?":    "",
		"Pour ou contre le revenu universel ?":        "",
		"Et si on avait tort ?":                       "",
		"Comment réduire le trafic au centre-ville ?": "",
		"Que faut-il faire du centre-ville ?":         "",
		"Quel avenir pour le centre-ville ?":          "",
		"À quoi sert l’école ?":                       "",
		"Dans quelle mesure faut-il taxer ?":          "",
		"L’avenir du centre-ville":                    "",
		"":                                            "",
		"?":                                           "",
	} {
		if got := strings.Join(r.Answers(q), "|"); got != want {
			t.Errorf("%q\n got %q\nwant %q", q, got, want)
		}
	}
}

// TestQuestionSet measures the reading on questions of all sorts. It fails when a wrong answer
// is proposed: one that is missed costs a line to write, a wrong one misleads.
func TestQuestionSet(t *testing.T) {
	r := reader(t)
	data, err := os.ReadFile("testdata/questions.tsv")
	if err != nil {
		t.Fatal(err)
	}
	named, right := 0, 0
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		q, want, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		got := strings.Join(r.Answers(q), "|")
		if got != want && got != "" {
			t.Errorf("%q\n got %q\nwant %q", q, got, want)
		}
		if want != "" {
			named++
		}
		if want != "" && got == want {
			right++
		}
	}
	t.Logf("%d of the %d questions that name an answer are read right", right, named)
	if right < 54 {
		t.Errorf("%d read right, 54 before", right)
	}
}

func TestEnglishAnswers(t *testing.T) {
	for q, want := range map[string]string{
		"Should we close the centre to cars?":               "We should close the centre to cars",
		"Shouldn’t we close the centre?":                    "We should close the centre",
		"Must I vote?":                                      "I must vote",
		"Is it time to act?":                                "It is time to act",
		"Do we need a toll?":                                "We need a toll",
		"Should our city centre be closed to private cars?": "Our city centre should be closed to private cars",
		"Should France adopt a carbon tax?":                 "France should adopt a carbon tax",
		"Should the United States leave NATO?":              "The United States should leave NATO",
		"Cars in town: should they be banned?":              "They should be banned",
		"Is the Swedish carbon tax effective?":              "The Swedish carbon tax is effective",
		"Is nuclear power a solution?":                      "Nuclear power is a solution",
		"Is the carbon tax a good idea or not?":             "The carbon tax is a good idea",
		"Which one: the train or the plane?":                "The train|The plane",
		"Keep the old logo or draw a new one?":              "Keep the old logo|Draw a new one",

		"Is the tax on carbon fair?":              "", // the subject ends nowhere the rules can see
		"Should schools ban phones?":              "",
		"Should we close the centre or tax cars?": "",
		"In town, trains or buses?":               "",
		"If we act, should it be now or later?":   "",
		"How do we cut traffic?":                  "",
		"To what extent should we act?":           "",
		"The future of the centre":                "",
		"":                                        "",
	} {
		if got := strings.Join(English(q), "|"); got != want {
			t.Errorf("%q\n got %q\nwant %q", q, got, want)
		}
	}
}

func TestAnswersAreNotRepeated(t *testing.T) {
	if got := reader(t).Answers("Faut-il fermer le centre ou faut-il fermer le centre ?"); !slices.Equal(got, []string{"Il faut fermer le centre"}) {
		t.Errorf("%q", got)
	}
}
