package summary

import "fmt"

// phrases is the wording of one language. Only the connecting words are
// translated: quoted statements and custom questions stay exactly as written.
type phrases struct {
	open, close string // quotation marks
	colon       string // ": " — French puts a no-break space before the colon
	someone     string
	placeholder string // a statement without text

	titleClaims, titleOtherClaims, titleAgreed, titleDisputed, titleLimits, titleMissing string

	argues, because, and, comma            string
	awaitsReview, stands, fails, undecided string
	proposes, noArgumentYet                string

	nobodyDisputes, noSourceYet string

	nature                              map[string]string
	theArgumentFor                      string
	questionsReasoning, disputesPremise string
	contradicts                         string
	doubts, limits, limitsReasoning     string
	objectionAwaitsReview, thisIs       string
	openQuestionAbout, answerTo         string
	openQuestionOn, inSupportOf         string
	awaitsAssessment, isDisputed        string
	unsourced                           func(n int) string
	headClaims, headAnswers             func(n int) string
	facing                              func(n int) string
	awaiting                            func(n int) string
	noObjectionYet                      string
	openQuestions                       func(n int) string
	nothingYet                          string
	caveat                              string

	// Which answers hold: after the quoted answer, or about all of them.
	holds, doesNotHold, isUndecided, unargued string
	severalHold, noneHolds, noneArgued        string
}

func pl(n int, one, other string) string {
	if n == 1 {
		return fmt.Sprintf(one, n)
	}
	return fmt.Sprintf(other, n)
}

var english = phrases{
	open: "“", close: "”", colon: ": ", someone: "Someone", placeholder: "(statement)",

	titleClaims: "Main claims", titleOtherClaims: "Other claims", titleAgreed: "Common ground", titleDisputed: "Where it is disputed", titleLimits: "Limits to keep in mind", titleMissing: "What is missing",

	argues: " argues that ", because: ", because ", and: " and ", comma: ", ",
	awaitsReview: ". This argument still awaits review.",
	stands:       ". It currently stands.",
	fails:        ". It currently does not hold: a validated objection has not been answered.",
	undecided:    ". Its standing is undecided: objections and counter-objections balance out.",
	proposes:     " proposes that ", noArgumentYet: ", without an argument yet.",

	nobodyDisputes: "Nobody disputes that ", noSourceYet: " — though no source has been given yet.",

	nature: map[string]string{
		"EMPIRICAL":    "a disagreement about the facts",
		"INFERENTIAL":  "a disagreement about the reasoning, not necessarily the facts",
		"AXIOLOGICAL":  "a disagreement about values or priorities",
		"DEFINITIONAL": "a disagreement about what the terms mean",
	},
	theArgumentFor:        "the argument for ",
	questionsReasoning:    " questions the reasoning that leads to ",
	disputesPremise:       " disputes the premise ",
	contradicts:           " contradicts ",
	doubts:                " doubts that it is shown that ",
	limits:                " adds a nuance, which does not bring it down, to ",
	limitsReasoning:       " adds a nuance to the reasoning that leads to ",
	objectionAwaitsReview: ". This objection awaits review.",
	thisIs:                ". This is %s.",
	openQuestionAbout:     "Open question about ",
	openQuestionOn:        "Open question on the argument ",
	inSupportOf:           " in support of ",
	answerTo:              "An answer to ",
	awaitsAssessment:      " awaits assessment.",
	isDisputed:            " is disputed.",
	unsourced: func(n int) string {
		return pl(n, "%d factual statement used in arguments has no source yet, for example ",
			"%d factual statements used in arguments have no source yet, for example ")
	},
	headClaims: func(n int) string { return pl(n, "%d main claim is on the table", "%d main claims are on the table") },
	headAnswers: func(n int) string {
		return pl(n, "%d possible answer is on the table", "%d possible answers are on the table")
	},
	facing:         func(n int) string { return pl(n, ", facing %d objection", ", facing %d objections") },
	awaiting:       func(n int) string { return fmt.Sprintf(" (%d awaiting review)", n) },
	noObjectionYet: ", with no objection yet",
	openQuestions:  func(n int) string { return pl(n, "; %d question remains open", "; %d questions remain open") },
	nothingYet:     "Nothing has been argued yet.",
	caveat: "Generated from the debate's own statements. “Stands” means that the objections made so far have been " +
		"answered, not that the claim is true.",

	holds: " currently stands.", doesNotHold: " does not currently stand.", isUndecided: " is undecided for now.",
	unargued:    " has no reviewed argument yet.",
	severalHold: "%d of them currently stand.", noneHolds: "None of them currently stands.",
	noneArgued: "None of them has a reviewed argument yet.",
}

// French and Portuguese counts: 0 and 1 take the singular.
func plFR(n int, one, other string) string {
	if n <= 1 {
		return fmt.Sprintf(one, n)
	}
	return fmt.Sprintf(other, n)
}

var french = phrases{
	open: "« ", close: " »", colon: " : ", someone: "Quelqu’un", placeholder: "(énoncé)",

	titleClaims: "Thèses principales", titleOtherClaims: "Autres thèses", titleAgreed: "Points d’accord", titleDisputed: "Points de désaccord", titleLimits: "Limites à garder en tête", titleMissing: "Ce qui manque",

	argues: " soutient que ", because: ", car ", and: " et ", comma: ", ",
	awaitsReview: ". Cet argument attend encore d’être relu.",
	stands:       ". Il tient pour l’instant.",
	fails:        ". Il ne tient pas pour l’instant : une objection validée est restée sans réponse.",
	undecided:    ". Son statut est indécis : objections et contre-objections s’équilibrent.",
	proposes:     " propose que ", noArgumentYet: ", sans argument pour l’instant.",

	nobodyDisputes: "Personne ne conteste que ", noSourceYet: " — mais aucune source n’a encore été donnée.",

	nature: map[string]string{
		"EMPIRICAL":    "d’un désaccord sur les faits",
		"INFERENTIAL":  "d’un désaccord sur le raisonnement, pas nécessairement sur les faits",
		"AXIOLOGICAL":  "d’un désaccord sur les valeurs ou les priorités",
		"DEFINITIONAL": "d’un désaccord sur le sens des termes",
	},
	theArgumentFor:        "l’argument en faveur de ",
	questionsReasoning:    " remet en cause le raisonnement qui mène à ",
	disputesPremise:       " conteste la prémisse ",
	contradicts:           " contredit ",
	doubts:                " doute de ",
	limits:                " apporte une nuance, qui ne le fait pas tomber, à ",
	limitsReasoning:       " apporte une nuance au raisonnement qui mène à ",
	objectionAwaitsReview: ". Cette objection attend d’être relue.",
	thisIs:                ". Il s’agit %s.",
	openQuestionAbout:     "Question ouverte sur ",
	openQuestionOn:        "Question ouverte sur l’argument ",
	inSupportOf:           " en faveur de ",
	answerTo:              "Une réponse à ",
	awaitsAssessment:      " attend d’être évaluée.",
	isDisputed:            " est contestée.",
	unsourced: func(n int) string {
		return plFR(n, "%d énoncé factuel utilisé dans les arguments n’a pas encore de source, par exemple ",
			"%d énoncés factuels utilisés dans les arguments n’ont pas encore de source, par exemple ")
	},
	headClaims: func(n int) string {
		return plFR(n, "%d thèse principale est sur la table", "%d thèses principales sont sur la table")
	},
	headAnswers: func(n int) string {
		return plFR(n, "%d réponse possible est sur la table", "%d réponses possibles sont sur la table")
	},
	facing:         func(n int) string { return plFR(n, ", face à %d objection", ", face à %d objections") },
	awaiting:       func(n int) string { return plFR(n, " (%d en attente de relecture)", " (%d en attente de relecture)") },
	noObjectionYet: ", sans objection pour l’instant",
	openQuestions: func(n int) string {
		return plFR(n, " ; %d question reste ouverte", " ; %d questions restent ouvertes")
	},
	nothingYet: "Rien n’a encore été argumenté.",
	caveat: "Généré à partir des énoncés du débat lui-même. « Tient » veut dire que les objections faites jusqu’ici " +
		"ont reçu une réponse, pas que c’est vrai.",

	holds: " tient pour l’instant.", doesNotHold: " ne tient pas pour l’instant.", isUndecided: " reste indécis pour l’instant.",
	unargued:    " n’a pas encore d’argument relu.",
	severalHold: "%d d’entre elles tiennent pour l’instant.", noneHolds: "Aucune ne tient pour l’instant.",
	noneArgued: "Aucune n’a encore d’argument relu.",
}

var wordings = map[string]phrases{"en": english, "fr": french, "es": spanish, "de": german, "it": italian, "pt": portuguese}

func phrasesFor(lang string) phrases {
	if p, ok := wordings[lang]; ok {
		return p
	}
	return english
}
