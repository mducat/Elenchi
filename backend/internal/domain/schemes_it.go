package domain

var schemesIT = map[string]schemeText{
	"causal_reasoning":     {"Argomento dalla causa all’effetto", "In generale, se accade A allora accadrà (può accadere) B; A è accaduto; dunque B."},
	"correlation_to_cause": {"Argomento dalla correlazione alla causa", "A e B sono correlati; dunque A causa B."},
	"consequences":         {"Argomento dalle conseguenze", "Se si realizza A, ne verranno plausibilmente conseguenze buone (cattive); dunque A (non) deve essere realizzato."},
	"practical_reasoning":  {"Ragionamento pratico (fondato su valori)", "Nelle circostanze C, compiere l’azione A raggiunge lo scopo G, che promuove il valore V; dunque A deve essere fatto."},
	"expert_opinion":       {"Argomento dall’opinione di un esperto", "E è esperto nel campo D; E afferma A; dunque A."},
	"analogy":              {"Argomento per analogia", "Il caso C1 è simile a C2; A vale in C1; dunque A vale in C2."},
	"definition":           {"Argomento dalla definizione", "Intesa in questo senso, la parola X ha la proprietà P; dunque ciò che si dice di X discende da ciò che la parola significa."},
	"sign":                 {"Argomento dall’indizio", "Trovare B è di solito un indizio di A; si trova B; dunque A."},
}

var questionsIT = map[string]string{
	"cr_counterfactual": "Quale sarebbe stato il risultato senza la causa (controfattuale)?",
	"cr_alternatives":   "Quali altre cause o fattori di confusione potrebbero spiegare l’effetto?",
	"cr_strength":       "Quanto è forte la generalizzazione causale, ed è sostenuta da prove?",
	"cr_timing":         "La causa precede l’effetto nel periodo indicato?",

	"cc_real":      "C’è davvero una correlazione, misurata in modo coerente nel periodo indicato?",
	"cc_chance":    "La correlazione potrebbe essere dovuta al caso o a una selezione?",
	"cc_third":     "Un terzo fattore potrebbe causare entrambe le cose?",
	"cc_direction": "E se fosse il contrario, con l’effetto che causa la causa?",

	"co_likely":       "Quanto sono probabili le conseguenze annunciate?",
	"co_evidence":     "Quali prove sostengono che queste conseguenze si verificheranno?",
	"co_opposite":     "Ci sono conseguenze di valore opposto da mettere sulla bilancia?",
	"co_distribution": "Chi sostiene i costi e chi riceve i benefici?",

	"pr_alternatives":  "Ci sono altre azioni che raggiungono lo stesso scopo?",
	"pr_side_effects":  "L’azione ha effetti collaterali che danneggiano altri valori?",
	"pr_circumstances": "Le circostanze indicate sono vere?",
	"pr_value":         "Il valore è davvero promosso, ed è condiviso?",

	"ex_expertise":  "L’esperto citato è credibile?",
	"ex_field":      "L’esperto è competente nel campo di questa affermazione?",
	"ex_said":       "Che cosa ha detto esattamente l’esperto (citazione esatta)?",
	"ex_reliable":   "L’esperto è affidabile e privo di conflitti di interesse?",
	"ex_consistent": "Altri esperti sono d’accordo?",
	"ex_evidence":   "La dichiarazione dell’esperto si basa su prove?",

	"an_differences": "Ci sono differenze rilevanti tra i due casi?",
	"an_holds":       "È davvero vero nel caso preso a confronto?",
	"an_counter":     "C’è un caso simile in cui non vale?",

	"df_sense":   "È questo il senso in cui la parola è intesa nel resto del dibattito?",
	"df_follows": "Discende dalla sola definizione, o da qualcosa che non è detto?",
	"df_other":   "La conclusione reggerebbe ancora con un’altra definizione della parola?",

	"si_strength": "Quanto è forte il legame tra l’indizio e ciò che segnala?",
	"si_other":    "Ci sono altri eventi che spiegherebbero l’indizio in modo più affidabile?",
}
