package domain

var schemesFR = map[string]schemeText{
	"causal_reasoning":     {"Argument de la cause à l’effet", "En général, si A se produit alors B se produira (peut se produire) ; A s’est produit ; donc B."},
	"correlation_to_cause": {"Argument de la corrélation à la cause", "A et B sont corrélés ; donc A cause B."},
	"consequences":         {"Argument par les conséquences", "Si A est réalisé, de bonnes (mauvaises) conséquences en découleront vraisemblablement ; donc A doit (ne doit pas) être réalisé."},
	"practical_reasoning":  {"Raisonnement pratique (fondé sur des valeurs)", "Dans les circonstances C, faire l’action A atteint le but G, qui promeut la valeur V ; donc A doit être fait."},
	"expert_opinion":       {"Argument d’autorité experte", "E est expert du domaine D ; E affirme A ; donc A."},
	"analogy":              {"Argument par analogie", "Le cas C1 est semblable au cas C2 ; A est vrai dans C1 ; donc A est vrai dans C2."},
	"definition":           {"Argument par la définition", "Pris dans ce sens, le mot X a la propriété P ; donc ce qu’on dit de X découle de ce que le mot veut dire."},
	"sign":                 {"Argument par l’indice", "Trouver B est généralement un indice de A ; B est constaté ; donc A."},
}

var questionsFR = map[string]string{
	"cr_counterfactual": "Quel aurait été le résultat sans la cause (contrefactuel) ?",
	"cr_alternatives":   "Quelles autres causes ou quels facteurs de confusion pourraient expliquer l’effet ?",
	"cr_strength":       "Quelle est la force de la généralisation causale, et est-elle étayée par des preuves ?",
	"cr_timing":         "La cause précède-t-elle l’effet sur la période indiquée ?",

	"cc_real":      "Y a-t-il vraiment une corrélation, mesurée de façon cohérente sur la période indiquée ?",
	"cc_chance":    "La corrélation pourrait-elle être due au hasard ou à un biais de sélection ?",
	"cc_third":     "Un troisième facteur pourrait-il causer les deux ?",
	"cc_direction": "Et si c’était l’inverse : l’effet causerait-il la cause ?",

	"co_likely":       "Quelle est la probabilité des conséquences annoncées ?",
	"co_evidence":     "Quelles preuves appuient l’idée que ces conséquences se produiront ?",
	"co_opposite":     "Y a-t-il des conséquences de valeur opposée qu’il faudrait mettre en balance ?",
	"co_distribution": "Qui supporte les coûts et qui reçoit les bénéfices ?",

	"pr_alternatives":  "Existe-t-il d’autres actions qui atteignent le même but ?",
	"pr_side_effects":  "L’action a-t-elle des effets secondaires qui nuisent à d’autres valeurs ?",
	"pr_circumstances": "Les circonstances indiquées sont-elles vraies ?",
	"pr_value":         "La valeur est-elle réellement promue, et est-elle partagée ?",

	"ex_expertise":  "L’expert cité est-il crédible ?",
	"ex_field":      "L’expert est-il compétent dans le domaine de cette affirmation ?",
	"ex_said":       "Qu’a dit exactement l’expert (citation exacte) ?",
	"ex_reliable":   "L’expert est-il fiable et sans conflit d’intérêts ?",
	"ex_consistent": "D’autres experts sont-ils d’accord ?",
	"ex_evidence":   "La déclaration de l’expert repose-t-elle sur des preuves ?",

	"an_differences": "Y a-t-il des différences pertinentes entre les deux cas ?",
	"an_holds":       "Est-ce vraiment vrai dans le cas pris pour comparaison ?",
	"an_counter":     "Existe-t-il un cas semblable où cela ne se vérifie pas ?",

	"df_sense":   "Est-ce le sens dans lequel le mot est pris dans le reste du débat ?",
	"df_follows": "Est-ce que cela découle de la seule définition, ou de quelque chose qui n’est pas dit ?",
	"df_other":   "La conclusion tiendrait-elle encore avec une autre définition du mot ?",

	"si_strength": "Quelle est la force du lien entre l’indice et ce qu’il signale ?",
	"si_other":    "D’autres événements expliqueraient-ils l’indice de façon plus fiable ?",
}
