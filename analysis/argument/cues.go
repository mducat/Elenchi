package argument

import (
	"regexp"
	"strings"
)

// cues are the words of one language that announce a move. Texts are matched with straight
// apostrophes, whatever their case.
type cues struct {
	joints                            *regexp.Regexp // where a sentence can be cut
	contrastWord, becauseWord, soWord map[string]bool
	subject, subordinate, verb        *regexp.Regexp // how a new claim starts; a clause that is not one alone
	intro                             *regexp.Regexp // words before a claim that are not part of it
	concludes, therefore, contrast    *regexp.Regexp
	disputes                          []dispute
	reported, own                     *regexp.Regexp // group 1: the claim
	refutedBy                         *regexp.Regexp // group 1 is what refutes the claim before
	doubts                            *regexp.Regexp // the words that report a claim show the author does not share it
	resumes                           *regexp.Regexp // a clause that takes up the words before the comma
	announces                         *regexp.Regexp // words that only announce what follows
	trailing                          *regexp.Regexp // a clause that completes the one before the comma
	ordinal, enumerates               *regexp.Regexp // "premièrement"; "pour trois raisons"
	next                              *regexp.Regexp // the author goes on from the reported claim
	grants                            *regexp.Regexp // the author reports a claim without sharing it
	you                               *regexp.Regexp // the person answered
	says                              *regexp.Regexp // a colon follows: "vous dites :"
	overlooks, since                  *regexp.Regexp
	elliptic                          *regexp.Regexp // a contrast without a verb
	reject, agree                     *regexp.Regexp
}

// dispute is a turn of phrase that rejects the claim in group 1. Group 2, if any, is what
// the author opposes to it.
type dispute struct {
	re    *regexp.Regexp
	back  bool // the reasons come before ("cela contredit l'idée que")
	after bool // the rejection comes after the claim
}

func re(s string) *regexp.Regexp { return regexp.MustCompile(`(?is)` + s) }

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Split(s, "|") {
		m[w] = true
	}
	return m
}

// skipIntro gives the number of code points before the claim itself.
func (c *cues) skipIntro(s string) int {
	n := 0
	for range 4 { // "mais à mon avis je pense que"
		loc := c.intro.FindStringIndex(s[n:])
		if loc == nil || loc[1] == 0 {
			break
		}
		n += loc[1]
	}
	return runeLen(s[:n])
}

func (c *cues) dropTherefore(s string) string {
	if loc := c.therefore.FindStringIndex(s); loc != nil && loc[0] > 0 {
		return s[:loc[0]] + " " + s[loc[1]:]
	}
	return s
}

// A rejection says little else: a long clause has a claim of its own.
const maxStance = 12

func (c *cues) rejects(s string) bool {
	return c.reject.MatchString(s) && len(strings.Fields(s)) <= maxStance
}

func (c *cues) agrees(s string) bool {
	return c.agree.MatchString(s) && len(strings.Fields(s)) <= maxStance
}

const (
	frSay   = `(?:dire|affirmer|prétendre|soutenir|croire|penser|conclure|écrire|supposer|déduire)`
	frFalse = `(?:faux|inexact|erroné|trompeur|exagéré|absurde|abusif|incorrect|excessif|simpliste)`
	frIdea  = `(?:l'idée|l'argument|l'affirmation|la thèse|l'hypothèse|la théorie|le mythe|le préjugé)`
	frThat  = `(?:que |qu'|selon laquelle |selon lequel |comme quoi )`
	frFail  = `(?:ne tien(?:t|nent) pas|ne repose sur|ne (?:me |nous )?convain\w* (?:pas|guère)|ne prouve|ne vaut|est (?:[^,]{1,30} (?:mais|et) )?(?:un cliché|un mythe|une erreur|une idée reçue|une légende|une blague|` + frFalse + `|fausse|infondée?|erronée|discutable|contestable|trompeuse|exagérée|réducteur|un raccourci|une caricature)|(?:me |nous )?(?:semble|paraît) ` + frFalse + `|me (?:fait rire|laisse sceptique)|relève d|revient à|n'a aucun)`

	enSay   = `(?:say|claim|argue|think|believe|conclude|suggest|assert|assume|pretend)`
	enFalse = `(?:wrong|false|untrue|incorrect|misleading|inaccurate|absurd|simplistic|a mistake|a myth)`
	enFail  = `(?:does(?:n't| not) (?:hold|stand|convince|follow)|is (?:just |simply )?(?:` + enFalse + `|a cliché|unfounded|questionable))`
)

var french = &cues{
	joints:       re(`\s*:\s+|(?:,|;)?\s+(?:mais|car|parce que|parce qu'|puisque |puisqu'|sauf que|sauf qu'|alors que|alors qu'|tandis que|tandis qu')\s*|,\s+(?:or|donc|pourtant|cependant|toutefois)\s+|,\s+(?:et\s+)?|\s+et\s+`),
	contrastWord: words("mais|sauf que|sauf qu'|pourtant|cependant|toutefois|or"),
	elliptic:     re(`^\s*(?:pas|non|même pas|surtout pas|` + frFalse + `|fausse|inexacte|trompeuse)(?:\s|$|\.)`),
	becauseWord:  words("car|parce que|parce qu'|puisque|puisqu'"),
	soWord:       words("donc"),
	subject: re(`^\s*(?:l[ea]s?|l'|un|une|des|ces?|cet|cette|cela|ça|c'|ils?|elles?|on|nous|vous|je|j'|tu|il|mon|ma|mes|ton|ta|tes|son|sa|ses|notre|nos|votre|vos|leurs?|` +
		`chaque|plusieurs|certaine?s|beaucoup|aucune?|personne|rien|tout|tous|toutes|là où|si|quand|du|aux?|en)(?:\s|$|\p{L})`),
	subordinate: re(`^(?:et |mais |or )?(?:si |s'il|quand |lorsqu|comme |là où |depuis qu|alors qu|bien qu|même si |tant qu|dès qu|pour qu|afin |avant d|avant qu|après qu|contrairement |malgré |tandis qu|pendant qu|parce qu|puisqu|plutôt |(?:dans|à|en|depuis|pendant|sur|chez|avec|sans|pour|selon|d'après|après|avant|au|aux) )`),
	verb:        re(`(?:^|\s|')(?:est|sont|était|étaient|sera|seront|serait|a|ont|avait|avaient|aura|aurait|fait|font|va|vont|peut|peuvent|pourrait|doit|doivent|devrait|faut|faudrait|reste|permet|réduit|augmente|baisse|améliore|\p{L}+(?:ait|aient|ent))(?:\s|$|,)`),
	intro: re(`^(?:mais|or|et|car|pourtant|cependant|toutefois|néanmoins|d'ailleurs|de plus|en plus|en outre|par ailleurs|ensuite|enfin|tout d'abord|d'abord|premièrement|deuxièmement|troisièmement|quatrièmement|en (?:premier|deuxième|second|troisième|dernier) lieu|en conclusion|pour conclure|en somme|au final|finalement|bien sûr|certes|en effet|en réalité|en fait|en vérité|au contraire|en revanche|par contre|hélas|malheureusement|moi(?:,| aussi)?|sauf qu(?:e |')|` +
		`donc oui|donc non|donc|ainsi|du coup|par conséquent|en conséquence|c'est pourquoi|dès lors|cela (?:montre|prouve|signifie|implique) (?:bien |donc )?qu(?:e |')|ce qui (?:montre|prouve|signifie) (?:bien |donc )?qu(?:e |')|on (?:peut|doit) (?:donc )?en (?:conclure|déduire) qu(?:e |')|` +
		`(?:moi )?(?:je|j')\s*(?:pense|crois|trouve|estime|considère|suis convaincue?|suis persuadée?|dirais|constate|maintiens|rappelle|ajoute)(?: plutôt| aussi| au contraire| donc| surtout| vraiment)? (?:qu(?:e |'))|` +
		`à mon avis|selon moi|d'après moi|pour moi|pour ma part|de mon côté|personnellement|franchement|honnêtement|oui|non|contrairement à (?:ce que [^,]{1,60}|[^,]{1,60}),|si je résume|pour résumer|en résumé|bref)(?:[\s,:]+|$)|^(?:contrairement à [^,]{1,60}),\s*|` +
		`^(?:sauf|cela (?:montre|prouve|signifie|implique)(?: bien| donc)?|ce qui (?:montre|prouve|signifie)(?: bien| donc)?|(?:je|j')\s*(?:pense|crois|trouve|estime|considère|suis convaincue?|suis persuadée?|dirais|constate|maintiens|rappelle|ajoute)(?: plutôt| aussi| au contraire| donc| surtout| vraiment)?|on (?:peut|doit) (?:donc )?en (?:conclure|déduire)) qu(?:e\s+|')`),
	concludes: re(`^(?:donc|en conclusion|pour conclure|en somme|au final|ainsi,|du coup|par conséquent|en conséquence|c'est pourquoi|dès lors|cela (?:montre|prouve|signifie|implique) (?:bien |donc )?qu|ce qui (?:montre|prouve|signifie) (?:bien |donc )?qu|on (?:peut|doit) (?:donc )?en (?:conclure|déduire) qu)`),
	therefore: re(`\s+donc\s+`),
	contrast:  re(`^(?:mais|or|pourtant|cependant|toutefois|néanmoins|en réalité|en fait|en vérité|en revanche|au contraire|sauf qu|par contre|hélas|malheureusement|peut-être|(?:je|j')\s*\p{L}+ (?:au contraire|plutôt) qu)[\s,e']|(?:le contraire|l'inverse|l'opposé)$|^.{0,60}\s(?:pourtant|quand même|en réalité|en fait)(?:\s|$)`),
	disputes: []dispute{
		{re: re(`(?:contredi\p{L}*|dément\p{L}*|réfute\p{L}*|infirme\p{L}*|invalide\p{L}*) (?:` + frIdea + ` |le fait )` + frThat + `(.+)$`), back: true},
		{re: re(`^(?:ça|cela|ceci|c'est|ce n'est)[^,]{0,20} (?:ne suffit pas|insuffisant|pas suffisant|pas assez) (?:pour|à) ` + frSay + `(?: \p{L}+(?:'hui)?)? (?:que |qu')(.+)$`), back: true},
		{re: re(`^(?:[^,]{1,20}, )?(?:(?:il est|c'est|il serait|ce serait)(?: \p{L}+)? ` + frFalse + `|(?:il|ce) n'est pas (?:vrai|exact|sérieux|juste|sûr|certain)) (?:de ` + frSay + ` |d'` + frSay + ` )?(?:que |qu')(.+)$`)},
		{re: re(`^(?:mais )?(?:rien|aucune \p{L}+|aucun \p{L}+) ne (?:permet (?:de |d')` + frSay + `|prouve|montre|démontre|indique|dit) (?:que |qu')(.+)$`)},
		{re: re(`^(?:mais )?je (?:doute|conteste|réfute|ne (?:crois|pense) pas)(?: \p{L}+)? (?:` + frIdea + ` )?(?:que |qu'|selon laquelle )(.+)$`)},
		{re: re(`^(?:mais )?(?:je ne (?:suis pas|partage pas)|je suis en désaccord|je rejette|je conteste)[^,]{0,30}?` + frIdea + ` ` + frThat + `(.+)$`)},
		{re: re(`^(?:mais )?(?:on|nul|nous|vous|tu|personne) ne peu\p{L}* (?:pas |plus |donc |sérieusement )*` + frSay + `(?: \p{L}+)? (?:que |qu')(.+)$`)},
		{re: re(`(?:^|\s)(?:a|as|avez|ont) (?:beau|bien beau) (?:\p{L}+er|dire|redire|écrire|prétendre|soutenir|croire)(?: \p{L}+)? (?:que |qu')(.+)$`)},
		{re: re(`(?:^|\s)(?:(?:a|as|avez|ont) (?:bien )?tort|(?:se|te|vous) tromp\p{L}+|fai\p{L}+ erreur|exagèr\p{L}+|ment\p{L}*)[^,]{0,25} (?:\p{L}+) (?:que |qu')(.+)$`)},
		{re: re(`^je ne partage pas (?:l'avis|le point de vue|l'opinion) [^,]{1,40}, (?:pour qui|selon qui|qui \p{L}+ que) (.+)$`)},
		{re: re(`^(?:mais )?(?:qui|comment) (?:peut|peuvent|pourrait|oserait|osez-vous|peux-tu|pouvez-vous)(?:-on)?(?: encore| sérieusement)? ` + frSay + `(?: \p{L}+)? (?:que |qu')(.+)$`)},
		{re: re(`^je ne vois pas (?:en quoi|comment|pourquoi) (.+)$`)},
		{re: re(`^(?:que |qu')(.+?), (?:permet\p{L}+-moi d'en|j'en|je n'y|c'est ` + frFalse + `|(?:cela|ça|c'est) (?:reste à|me fait)).*$`), after: true},
		{re: re(`^` + frIdea + ` ` + frThat + `(.+?) ` + frFail + `.*$`), after: true},
		{re: re(`^` + frSay + ` (?:que |qu')(.+?),? c'est (?:mal (?:connaître|comprendre)|méconnaître|se tromper|une? (?:erreur|contresens|raccourci)|aller (?:un peu )?vite|` + frFalse + `).*$`), after: true},
		{re: re(`^` + frSay + ` (?:que |qu')(.+?) ` + frFail + `.*$`), after: true},
		{re: re(`^` + frSay + ` (?:que |qu')(.+?) (?:oublie|ignore|néglige|passe sous silence|c'est (?:oublier|ignorer|négliger)) (?:que |qu')(.+)$`), after: true},
	},
	reported:   re(`^(?:mais |or |et )?(?:\p{L}+, )?(?:(?:selon|d'après|pour) [^,]{1,40}, |il paraît (?:que |qu')|(?:j'entends|je lis|j'ai (?:lu|entendu))(?: [^,:]{1,30}?)? (?:que |qu')|(?:on|certains) (?:me|nous) (?:dit|disent) (?:que |qu')|(?:je veux bien|admettons|supposons) (?:que |qu')(?:on dise (?:que |qu'))?|[^,:]{1,45}? (?:dis|dit|dites|disent|écris|écrit|écrivez|écrivent|affirm(?:e|es|ez|ent)|soutien(?:s|t|nent)|soutenez|prétend(?:s|ez|ent)?|répèt(?:e|es|ent)|répétez|pens(?:e|es|ez|ent)|croi(?:s|t|ent)|croyez|estim(?:e|es|ez|ent)|assur(?:e|es|ez|ent)|avanc(?:e|es|ez|ent)|considèr(?:e|es|ent)|raconte(?:nt|s)?|sor(?:s|t|tez|tent)|insist(?:e|es|ez|ent)|jur(?:e|es|ez|ent)|clam(?:e|es|ez|ent)|martèle(?:nt|s)?|rétorqu(?:e|es|ez|ent)|a (?:dit|écrit|affirmé|soutenu)|as (?:dit|écrit|affirmé)|avez (?:dit|écrit|affirmé))(?: \p{L}+)?(?: que | qu'))(.+)$`),
	own:        re(`(?:^|\s)(?:je|nous (?:disons|pensons)|ne|personne|moi|ma part|nous,)(?:\s|$)|(?:^|\s)(?:j'|n')|^(?:pour|selon|d'après) (?:moi|nous|cela|ça|que|l[ae]s? (?:étude|rapport|chiffre|donnée|enquête))`),
	grants:     re(`^(?:je veux bien|admettons|supposons|j'entends|je lis|j'ai (?:lu|entendu))\s`),
	refutedBy:  re(`^ce que (?:démen\p{L}+|contredi\p{L}+|réfute\p{L}*|infirme\p{L}*|conteste\p{L}*) (.+)$`),
	next:       re(`^(?:alors|donc|et|aussi|cela suffit|c'est pour)[\s,]|(?:s'en|en) réjoui|^(?:il faut|prévoy|pren|fais|faites)`),
	resumes:    re(`^\s*(?:c'|ça |cela |ce (?:n'|serait|sera))`),
	announces:  re(`(?:est|sont|semble|reste) (?:\p{L}+ ){0,3}(?:claire?|formel(?:le)?|catégorique|simple|net(?:te)?|éloquente?)s?$`),
	trailing:   re(`^\s*(?:là où|si |s'il |quand |lorsqu|alors qu|même si|bien qu|puisqu|dès qu|tant qu)`),
	ordinal:    re(`^(?:et |mais )?(?:premièrement|deuxièmement|troisièmement|quatrièmement|d'abord|tout d'abord|ensuite|puis|enfin|en (?:premier|deuxième|second|troisième|dernier) lieu|la (?:première|deuxième|seconde|troisième|dernière) (?:raison )?est)[\s,]`),
	enumerates: re(`,? (?:pour|voici|et voici|j'ai|il y a) (?:au moins )?(?:deux|trois|quatre|cinq|six|plusieurs|quelques|les|\d+) (?:\p{L}+ )?(?:raisons|arguments)(?: \p{L}+)?$`),
	doubts:     re(`(?:^|\s)(?:tu|vous|t'as)\s|prétend|raconte|(?:on|certains) (?:me|nous) |j'entends|je lis|il paraît`),
	you:        re(`(?:^|\s)(?:tu|vous|t'as)\s`),
	says:       re(`^[^,:]{1,45}\s(?:dis|dit|dites|disent|écris|écrit|écrivez|écrivent|affirm\p{L}+|soutien\p{L}+|prétend\p{L}*|répèt\p{L}+|cite)(?: \p{L}+)?$`),
	overlooks:  re(`^(?:c'est|ce serait|mais c'est)?\s*(?:oubli(?:e|er|ent)|ignor(?:e|er|ent)|néglig(?:e|er|ent)) (?:que |qu')(.+)$`),
	since:      re(`^(?:ce n'est|c'est) (?:plus (?:vrai|le cas|exact)|faux) depuis ([^,]+), qui (.+)$`),
	reject: re(`(?:^(?:mais )?(?:non|faux|inexact|archi-?faux|absurde|ridicule)$|(?:est|sont) (?:contredit|démenti)e?s? par|n'y crois (?:pas|guère)|ne suis pas (?:du tout |tout à fait |si |vraiment )?(?:d'accord|convaincue?|sûre?|certaine?)|n'en suis pas|en désaccord|c'est (?:tout simplement |complètement |totalement |simplement )?` + frFalse +
		`|ce n'est (?:pas|plus) (?:vrai|exact|le cas|si simple|aussi simple|sérieux)|n'est pas (?:vrai|fondée?|exacte?|sérieuse?)|n'importe quoi|(?:argument|affirmation|comparaison|idée|raisonnement|chiffre|thèse|cela|ça|elle|il)[^,]{0,30} ` + frFail + `|j'en doute|n'en crois (?:rien|pas)|(?:montre|prouve|cite)(?:z|s)?-(?:moi|nous|le)|où (?:sont|est) (?:l[ea]s? |tes |vos |ta |votre )?(?:preuve|source|chiffre)|permettez-moi d'en douter|pas convaincue?|ne tient pas(?: debout)?$)`),
	agree: re(`(?:^comme (?:le |l')|(?:a|as|avez|ont) (?:bien |tout à fait )?raison|^(?:je )?(?:confirme|partage|rejoins)|(?:^|[^s] )suis (?:tout à fait |entièrement )?d'accord|c'est (?:vrai|exact|juste)|^(?:tout à fait|exactement|effectivement)$)`),
}

var english = &cues{
	joints:       re(`\s*:\s+|(?:,|;)?\s+(?:but|because|since|except that|whereas|while)\s+|,\s+(?:so|yet|however|therefore)\s+|,\s+(?:and\s+)?|\s+and\s+`),
	contrastWord: words("but|yet|however|except that"),
	elliptic:     re(`^\s*(?:not|never)\s`),
	becauseWord:  words("because|since"),
	soWord:       words("so|therefore"),
	subject: re(`^\s*(?:(?:the|an?|this|that|these|those|it|its|he|she|they|we|you|i|there|my|your|our|their|his|her|each|every|some|many|most|where|if|when|in)\s|` +
		`\S+(?:\s+\S+){0,4}\s+(?:is|are|was|were|has|have|had|will|would|can|could|should|must|may|might|do|does|did|fell|rose)\s)`),
	subordinate: re(`^(?:and |but |yet )?(?:if|when|where|while|as|since|because|although|though|unless|before|after|once|whereas|in|unlike|despite|rather|at|on|with|without|for|according) `),
	verb:        re(`(?:^|\s)(?:is|are|was|were|be|has|have|had|will|would|can|could|should|must|may|might|do|does|did|say|says|find|cut|fell|rose|keep|[a-z]{3,}(?:s|ed|n't)|[a-z]+n't)(?:\s|$|,)|'s\s`),
	intro: re(`^(?:but|yet|and|or|so|thus|hence|therefore|however|because|moreover|besides|also|indeed|actually|in fact|in reality|on the contrary|on the other hand|first|firstly|second|secondly|third|thirdly|finally|lastly|in conclusion|to conclude|of course|so yes|so no|yes|no|as a result|consequently|in my view|in my opinion|to me|personally|frankly|to sum up|in short|unlike [^,]{1,60},|contrary to [^,]{1,60},)(?:[\s,:]+|$)|` +
		`^(?:(?:this|that|which) (?:shows|proves|means|implies)|i (?:really |also |still )?(?:think|believe|find|feel|maintain|am convinced|would say)|we can conclude)(?: that)?\s+|^except that\s+`),
	concludes: re(`^(?:in conclusion,|to conclude,|so|thus|hence|therefore|consequently|as a result|(?:this|that|which) (?:shows|proves|means|implies))\s`),
	therefore: re(`\s+therefore\s+`),
	contrast:  re(`^(?:but|yet|however|actually|in fact|in reality|on the contrary|on the other hand|except that)[\s,]|the opposite$`),
	disputes: []dispute{
		{re: re(`(?:contradicts?|refutes?|disproves?) (?:the (?:idea|claim|argument|view) )?that (.+)$`), back: true},
		{re: re(`(?:is|are)(?: not|n't) enough to ` + enSay + ` (?:\p{L}+ )?that (.+)$`), back: true},
		{re: re(`^(?:so )?(?:it is|it's|it would be)(?: \p{L}+)? ` + enFalse + ` (?:to ` + enSay + ` )?that (.+)$`)},
		{re: re(`^(?:but )?(?:nothing|no \p{L}+) (?:proves|shows|suggests|indicates) that (.+)$`)},
		{re: re(`^(?:but )?i (?:doubt|dispute|(?:don't|do not) (?:think|believe))(?: the (?:idea|claim))?(?: that)? (.+)$`)},
		{re: re(`^(?:but )?i (?:disagree|(?:don't|do not) agree) (?:with the (?:idea|claim) )?that (.+)$`)},
		{re: re(`(?:^|\s)(?:is|are|'re|'s) (?:wrong|mistaken)[^,]{0,25} that (.+)$`)},
		{re: re(`^(?:you|we|nobody|no one) (?:can't|cannot|can) (?:seriously )?` + enSay + ` that (.+)$`)},
		{re: re(`^the (?:idea|claim|argument) that (.+?) ` + enFail + `.*$`), after: true},
		{re: re(`^(?:to )?(?:saying|claiming|arguing|` + enSay + `) that (.+?) ` + enFail + `.*$`), after: true},
		{re: re(`^(?:to )?(?:saying|claiming|arguing|` + enSay + `) that (.+?) (?:ignores|overlooks|forgets) that (.+)$`), after: true},
	},
	reported:   re(`^(?:but |and )?(?:according to [^,]{1,40}, |[^,:]{1,45}? (?:say|says|write|writes|claim|claims|argue|argues|think|thinks|believe|believes|insist|insists|maintain|maintains)(?: that)? )(.+)$`),
	own:        re(`(?:^|\s)(?:i|we|nobody|no one|not|don't|doesn't)(?:\s|$)|^according to (?:the|a) (?:study|report|survey|data)`),
	grants:     re(`^(?:suppose|let's say|granted) `),
	refutedBy:  re(`^which is (?:contradicted|refuted|disproved) by (.+)$`),
	next:       re(`^(?:then|so|and|let's|this is why)[\s,]`),
	resumes:    re(`^\s*(?:it's|it is|that's|that is) `),
	announces:  re(`(?:is|are) (?:\p{L}+ ){0,3}(?:clear|formal|simple)$`),
	trailing:   re(`^\s*(?:where |if |when |although |even if |unless )`),
	ordinal:    re(`^(?:and |but )?(?:first|firstly|second|secondly|third|thirdly|finally|lastly|then|next)[\s,]`),
	enumerates: re(`,? for (?:at least )?(?:two|three|four|five|six|several|a few|these|\d+) (?:\p{L}+ )?reasons$`),
	doubts:     re(`(?:^|\s)you\s|claims?\s|pretend`),
	you:        re(`(?:^|\s)you\s`),
	says:       re(`^[^,:]{1,45}\s(?:says?|writes?|claims?|argues?|said|wrote)$`),
	overlooks:  re(`^(?:that |this )?(?:ignores|overlooks|forgets|neglects) that (.+)$`),
	since:      re(`^(?:that|this|it) (?:stopped being true|is no longer true|is no longer the case) (?:with|since) ([^,]+), which (.+)$`),
	reject:     re(`(?:don't (?:buy|believe) (?:it|that|this)|(?:don't|do not) agree|disagree|not (?:so |quite |really )?(?:convinced|sure|true)|(?:that|this|it)(?:'s| is| is just| is simply) (?:simply |just |plain )?` + enFalse + `|` + enFail + `|i doubt it)`),
	agree:      re(`(?:^as |(?:is|are|'re) (?:quite |absolutely )?right|^i (?:fully |totally )?agree|that's (?:true|right|correct)|^(?:exactly|indeed)$)`),
}
