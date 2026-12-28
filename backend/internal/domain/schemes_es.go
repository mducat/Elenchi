package domain

var schemesES = map[string]schemeText{
	"causal_reasoning":     {"Argumento de la causa al efecto", "En general, si ocurre A, entonces ocurrirá (podría ocurrir) B; ocurrió A; por tanto, B."},
	"correlation_to_cause": {"Argumento de la correlación a la causa", "A y B están correlacionados; por tanto, A causa B."},
	"consequences":         {"Argumento por las consecuencias", "Si se lleva a cabo A, es verosímil que haya buenas (malas) consecuencias; por tanto, A (no) debe llevarse a cabo."},
	"practical_reasoning":  {"Razonamiento práctico (basado en valores)", "En las circunstancias C, hacer la acción A alcanza el objetivo G, que promueve el valor V; por tanto, debe hacerse A."},
	"expert_opinion":       {"Argumento de la opinión de un experto", "E es experto en el ámbito D; E afirma A; por tanto, A."},
	"analogy":              {"Argumento por analogía", "El caso C1 es semejante a C2; A es cierto en C1; por tanto, A es cierto en C2."},
	"definition":           {"Argumento por la definición", "Tomada en este sentido, la palabra X tiene la propiedad P; por tanto, lo que se dice de X se deduce de lo que significa la palabra."},
	"sign":                 {"Argumento por el indicio", "Encontrar B suele ser un indicio de A; se encuentra B; por tanto, A."},
}

var questionsES = map[string]string{
	"cr_counterfactual": "¿Cuál habría sido el resultado sin la causa (contrafactual)?",
	"cr_alternatives":   "¿Qué otras causas o factores de confusión podrían explicar el efecto?",
	"cr_strength":       "¿Qué fuerza tiene la generalización causal, y la respaldan las pruebas?",
	"cr_timing":         "¿Precede la causa al efecto en el periodo indicado?",

	"cc_real":      "¿Hay de verdad una correlación, medida de forma coherente en el periodo indicado?",
	"cc_chance":    "¿Podría deberse la correlación al azar o a un sesgo de selección?",
	"cc_third":     "¿Podría un tercer factor causar ambas cosas?",
	"cc_direction": "¿Y si fuera al revés: el efecto causa la causa?",

	"co_likely":       "¿Qué probabilidad tienen las consecuencias anunciadas?",
	"co_evidence":     "¿Qué pruebas respaldan que estas consecuencias ocurrirán?",
	"co_opposite":     "¿Hay consecuencias de valor opuesto que habría que sopesar?",
	"co_distribution": "¿Quién soporta los costes y quién recibe los beneficios?",

	"pr_alternatives":  "¿Hay otras acciones que alcancen el mismo objetivo?",
	"pr_side_effects":  "¿Tiene la acción efectos secundarios que perjudiquen a otros valores?",
	"pr_circumstances": "¿Son ciertas las circunstancias indicadas?",
	"pr_value":         "¿Se promueve de verdad el valor, y es compartido?",

	"ex_expertise":  "¿Es creíble el experto citado?",
	"ex_field":      "¿Es competente el experto en el ámbito de esta afirmación?",
	"ex_said":       "¿Qué dijo exactamente el experto (cita literal)?",
	"ex_reliable":   "¿Es fiable el experto y está libre de conflictos de intereses?",
	"ex_consistent": "¿Están de acuerdo otros expertos?",
	"ex_evidence":   "¿Se apoya en pruebas la declaración del experto?",

	"an_differences": "¿Hay diferencias pertinentes entre los dos casos?",
	"an_holds":       "¿Es realmente cierto en el caso tomado como comparación?",
	"an_counter":     "¿Hay un caso semejante en el que no se cumpla?",

	"df_sense":   "¿Es este el sentido en que se toma la palabra en el resto del debate?",
	"df_follows": "¿Se deduce solo de la definición, o de algo que no se dice?",
	"df_other":   "¿Se sostendría la conclusión con otra definición de la palabra?",

	"si_strength": "¿Qué fuerza tiene la relación entre el indicio y lo que señala?",
	"si_other":    "¿Hay otros hechos que expliquen el indicio de forma más fiable?",
}
