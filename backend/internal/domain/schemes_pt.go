package domain

var schemesPT = map[string]schemeText{
	"causal_reasoning":     {"Argumento da causa ao efeito", "Em geral, se A ocorre, então B ocorrerá (pode ocorrer); A ocorreu; logo, B."},
	"correlation_to_cause": {"Argumento da correlação à causa", "A e B estão correlacionados; logo, A causa B."},
	"consequences":         {"Argumento pelas consequências", "Se A for realizado, é plausível que haja boas (más) consequências; logo, A (não) deve ser realizado."},
	"practical_reasoning":  {"Raciocínio prático (baseado em valores)", "Nas circunstâncias C, fazer a ação A atinge o objetivo G, que promove o valor V; logo, A deve ser feito."},
	"expert_opinion":       {"Argumento da opinião de um especialista", "E é especialista no domínio D; E afirma A; logo, A."},
	"analogy":              {"Argumento por analogia", "O caso C1 é semelhante a C2; A é verdade em C1; logo, A é verdade em C2."},
	"definition":           {"Argumento pela definição", "Tomada neste sentido, a palavra X tem a propriedade P; logo, o que se diz de X decorre do que a palavra significa."},
	"sign":                 {"Argumento pelo indício", "Encontrar B costuma ser um indício de A; B é encontrado; logo, A."},
}

var questionsPT = map[string]string{
	"cr_counterfactual": "Qual teria sido o resultado sem a causa (contrafactual)?",
	"cr_alternatives":   "Que outras causas ou fatores de confusão poderiam explicar o efeito?",
	"cr_strength":       "Qual é a força da generalização causal, e ela é sustentada por provas?",
	"cr_timing":         "A causa precede o efeito no período indicado?",

	"cc_real":      "Existe mesmo uma correlação, medida de forma coerente no período indicado?",
	"cc_chance":    "A correlação poderia se dever ao acaso ou a um viés de seleção?",
	"cc_third":     "Um terceiro fator poderia causar as duas coisas?",
	"cc_direction": "E se fosse o contrário, com o efeito causando a causa?",

	"co_likely":       "Qual é a probabilidade das consequências anunciadas?",
	"co_evidence":     "Que provas sustentam que essas consequências vão ocorrer?",
	"co_opposite":     "Há consequências de valor oposto que deveriam ser ponderadas?",
	"co_distribution": "Quem arca com os custos e quem recebe os benefícios?",

	"pr_alternatives":  "Há outras ações que atinjam o mesmo objetivo?",
	"pr_side_effects":  "A ação tem efeitos colaterais que prejudicam outros valores?",
	"pr_circumstances": "As circunstâncias indicadas são verdadeiras?",
	"pr_value":         "O valor é realmente promovido, e é compartilhado?",

	"ex_expertise":  "O especialista citado é confiável no que diz?",
	"ex_field":      "O especialista é competente no domínio desta afirmação?",
	"ex_said":       "O que exatamente o especialista disse (citação exata)?",
	"ex_reliable":   "O especialista é idôneo e livre de conflitos de interesse?",
	"ex_consistent": "Outros especialistas concordam?",
	"ex_evidence":   "A declaração do especialista se apoia em provas?",

	"an_differences": "Há diferenças relevantes entre os dois casos?",
	"an_holds":       "Isso é mesmo verdade no caso usado para comparação?",
	"an_counter":     "Há um caso semelhante em que isso não se verifica?",

	"df_sense":   "É este o sentido em que a palavra é tomada no resto do debate?",
	"df_follows": "Isso decorre só da definição, ou de algo que não foi dito?",
	"df_other":   "A conclusão ainda se sustentaria com outra definição da palavra?",

	"si_strength": "Qual é a força da ligação entre o indício e o que ele aponta?",
	"si_other":    "Há outros acontecimentos que explicariam o indício de forma mais confiável?",
}
