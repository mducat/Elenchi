package domain

var schemesDE = map[string]schemeText{
	"causal_reasoning":     {"Argument von der Ursache auf die Wirkung", "Im Allgemeinen gilt: Tritt A ein, dann tritt B ein (kann B eintreten); A ist eingetreten; also B."},
	"correlation_to_cause": {"Argument von der Korrelation auf die Ursache", "A und B sind korreliert; also verursacht A B."},
	"consequences":         {"Argument aus den Folgen", "Wird A herbeigeführt, treten plausibel gute (schlechte) Folgen ein; also soll A (nicht) herbeigeführt werden."},
	"practical_reasoning":  {"Praktische Überlegung (auf Werte gestützt)", "Unter den Umständen C erreicht die Handlung A das Ziel G, das den Wert V fördert; also soll A getan werden."},
	"expert_opinion":       {"Argument aus der Meinung von Fachleuten", "E ist Experte im Gebiet D; E behauptet A; also A."},
	"analogy":              {"Analogieargument", "Fall C1 ist Fall C2 ähnlich; A gilt in C1; also gilt A in C2."},
	"definition":           {"Argument aus der Definition", "In diesem Sinn verstanden hat das Wort X die Eigenschaft P; also folgt das, was man von X sagt, aus der Bedeutung des Worts."},
	"sign":                 {"Argument aus dem Anzeichen", "B zu finden ist im Allgemeinen ein Anzeichen für A; B wird gefunden; also A."},
}

var questionsDE = map[string]string{
	"cr_counterfactual": "Was wäre ohne die Ursache herausgekommen (kontrafaktisch)?",
	"cr_alternatives":   "Welche anderen Ursachen oder Störfaktoren könnten die Wirkung erklären?",
	"cr_strength":       "Wie stark ist die kausale Verallgemeinerung, und wird sie durch Belege gestützt?",
	"cr_timing":         "Geht die Ursache der Wirkung im genannten Zeitraum voraus?",

	"cc_real":      "Gibt es wirklich eine Korrelation, über den genannten Zeitraum einheitlich gemessen?",
	"cc_chance":    "Könnte die Korrelation auf Zufall oder auf einer Auswahlverzerrung beruhen?",
	"cc_third":     "Könnte ein dritter Faktor beides verursachen?",
	"cc_direction": "Könnte es umgekehrt sein, sodass die Wirkung die Ursache hervorruft?",

	"co_likely":       "Wie wahrscheinlich sind die genannten Folgen?",
	"co_evidence":     "Welche Belege stützen die Annahme, dass diese Folgen eintreten?",
	"co_opposite":     "Gibt es Folgen von entgegengesetztem Wert, die abzuwägen wären?",
	"co_distribution": "Wer trägt die Kosten, und wer hat den Nutzen?",

	"pr_alternatives":  "Gibt es andere Handlungen, die dasselbe Ziel erreichen?",
	"pr_side_effects":  "Hat die Handlung Nebenwirkungen, die anderen Werten schaden?",
	"pr_circumstances": "Stimmen die genannten Umstände?",
	"pr_value":         "Wird der Wert wirklich gefördert, und wird er geteilt?",

	"ex_expertise":  "Wie glaubwürdig ist die zitierte Fachperson?",
	"ex_field":      "Ist die Fachperson auf dem Gebiet dieser Behauptung kompetent?",
	"ex_said":       "Was genau hat die Fachperson gesagt (wörtliches Zitat)?",
	"ex_reliable":   "Ist die Fachperson zuverlässig und frei von Interessenkonflikten?",
	"ex_consistent": "Sind andere Fachleute derselben Meinung?",
	"ex_evidence":   "Beruht die Aussage der Fachperson auf Belegen?",

	"an_differences": "Gibt es relevante Unterschiede zwischen den beiden Fällen?",
	"an_holds":       "Stimmt es im Vergleichsfall wirklich?",
	"an_counter":     "Gibt es einen ähnlichen Fall, in dem es nicht gilt?",

	"df_sense":   "Wird das Wort im Rest der Debatte in diesem Sinn verstanden?",
	"df_follows": "Folgt es allein aus der Definition oder aus etwas, das nicht gesagt wird?",
	"df_other":   "Würde die Schlussfolgerung mit einer anderen Definition des Worts noch gelten?",

	"si_strength": "Wie stark hängen das Anzeichen und das, worauf es hinweist, zusammen?",
	"si_other":    "Gibt es andere Ereignisse, die das Anzeichen verlässlicher erklären würden?",
}
