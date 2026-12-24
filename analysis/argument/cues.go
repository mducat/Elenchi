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
	reason                            *regexp.Regexp // "parce que" at the start of a sentence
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

	// In a reply, where the claim answered is known (reply.go).
	denies, assents *regexp.Regexp   // a clause that only takes sides
	grantsThat      *regexp.Regexp   // "c'est vrai que": group 1 is a claim
	greets, yes, no []*regexp.Regexp // words that open it; group 1 is what to take off
	hence           *regexp.Regexp   // what follows is drawn from the claim answered
	faults, credits *regexp.Regexp   // a claim that judges the one answered: "c'est trop cher"
	demands         *regexp.Regexp   // it says what must be done
	speaks          *regexp.Regexp   // the author speaks to the others, "je vous signale …"
	negates         *regexp.Regexp
	fewer           *regexp.Regexp  // the contrary of "plus", "more"
	common          map[string]bool // words that tell nothing about the subject
}

// dispute is a turn of phrase that rejects the claim in group 1. Group 2, if any, is what
// the author opposes to it.
type dispute struct {
	re    *regexp.Regexp
	back  bool // the reasons come before ("cela contredit l'idée que")
	after bool // the rejection comes after the claim
}

func re(s string) *regexp.Regexp { return regexp.MustCompile(`(?is)` + s) }

// opening builds the words that open a reply: alone or before a mark, and those that a space
// may follow.
func opening(marked, spaced string, others ...*regexp.Regexp) []*regexp.Regexp {
	return append([]*regexp.Regexp{
		re(`^((?:` + marked + `|` + spaced + `)\s*(?:[,;:!.…)]+\s*|$))`),
		re(`^((?:` + spaced + `)\s+)`),
	}, others...)
}

// thanks go up to the next mark, or to what follows them: "bravo pour cette idée, car …".
var (
	thanksFR = re(`^((?:un grand |mille )?(?:merci|bravo|félicitations|chapeau)(?:\s.*?)?)(?:[,;:.!…]|\s(?:car|mais|parce que|et)\s|$)`)
	thanksEN = re(`^((?:many |a big )?(?:thanks|thank you|bravo|congratulations|well done|kudos)(?:\s.*?)?)(?:[,;:.!…]|\s(?:because|but|and)\s|$)`)
)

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

// sideOf reads a clause that only says what a reply thinks of the claim answered.
func (c *cues) sideOf(s string) side {
	switch {
	case len(strings.Fields(s)) > maxStance:
		return sideOpen
	case c.denies.MatchString(s):
		return sideAgainst
	case c.assents.MatchString(s):
		return sideFor
	}
	return sideOpen
}

const (
	frSay   = `(?:dire|affirmer|prétendre|soutenir|croire|penser|conclure|écrire|supposer|déduire)`
	frFalse = `(?:faux|inexact|erroné|trompeur|exagéré|absurde|abusif|incorrect|excessif|simpliste)`
	frIdea  = `(?:l'idée|l'argument|l'affirmation|la thèse|l'hypothèse|la théorie|le mythe|le préjugé)`
	frThat  = `(?:que |qu'|selon laquelle |selon lequel |comme quoi )`
	frFail  = `(?:ne tien(?:t|nent) pas|ne repose sur|ne (?:me |nous )?convain\w* (?:pas|guère)|ne prouve|ne vaut|est (?:[^,]{1,30} (?:mais|et) )?(?:un cliché|un mythe|une erreur|une idée reçue|une légende|une blague|` + frFalse + `|fausse|infondée?|erronée|discutable|contestable|trompeuse|exagérée|réducteur|un raccourci|une caricature)|(?:me |nous )?(?:semble|paraît) ` + frFalse + `|me (?:fait rire|laisse sceptique)|relève d|revient à|n'a aucun)`

	// "cette idée", "ça": what a reply calls the claim it answers.
	frIt    = `(?:(?:à |avec |de |sur |en )?(?:ça|cela|ceci|toi|vous|lui|elle|tout (?:ça|cela)|(?:(?:cette|ce|cet|ton|ta|votre|la|le) |l')(?:idée|proposition|projet|avis|point de vue|principe|mesure|solution|opinion|analyse|argument|affirmation|thèse|constat|raisonnement|initiative|auteur|commentaire|message))(?:,? (?:du tout|non plus|aussi|à 100 ?%|dans l'ensemble|en l'état|pour (?:plusieurs|deux|trois|ces) raisons))?)`
	frHow   = `(?:(?:tout à fait|entièrement|totalement|complètement|absolument|vraiment|plutôt|globalement|assez|très|fermement|personnellement|donc|également|aussi|100 ?%|bien|pas du tout|surtout) ){0,2}`
	frIdeas = `(?:idée|proposition|initiative|mesure|solution|remarque|suggestion|réflexion|analyse)s?`

	enSay   = `(?:say|claim|argue|think|believe|conclude|suggest|assert|assume|pretend)`
	enFalse = `(?:wrong|false|untrue|incorrect|misleading|inaccurate|absurd|simplistic|a mistake|a myth)`
	enIt    = `(?:(?:this|that|it|you|all of this)|(?:this|that|the|your) (?:idea|proposal|suggestion|project|view|opinion|principle|measure|solution|analysis|argument|claim|statement|initiative|author|comment|post|point|motion))(?:,? (?:a lot|very much|too|as well|completely|totally|fully|wholeheartedly|at all|either|in principle))?`
	enHow   = `(?:(?:fully|totally|completely|strongly|absolutely|wholeheartedly|really|also|generally|firmly|respectfully|do|can only|would|definitely|all|very|entirely|quite|personally|therefore|partly) ){0,2}`
	enIdeas = `(?:idea|proposal|initiative|suggestion|measure|solution)s?`
	enFail  = `(?:does(?:n't| not) (?:hold|stand|convince|follow)|is (?:just |simply )?(?:` + enFalse + `|a cliché|unfounded|questionable))`
)

var french = &cues{
	joints:       re(`\s*:\s+|(?:,|;)?\s+(?:mais|car|parce que|parce qu'|puisque |puisqu'|sauf que|sauf qu'|alors que|alors qu'|tandis que|tandis qu')\s*|,\s+(?:or|donc|pourtant|cependant|toutefois)\s+|,\s+(?:et\s+)?|\s+et\s+`),
	contrastWord: words("mais|sauf que|sauf qu'|pourtant|cependant|toutefois|or"),
	elliptic:     re(`^\s*(?:pas|non|même pas|surtout pas|` + frFalse + `|fausse|inexacte|trompeuse)(?:\s|$|\.)`),
	becauseWord:  words("car|parce que|parce qu'|puisque|puisqu'"),
	reason:       re(`^(?:car\s+|(?:parce |puis)qu(?:e\s+|'))`),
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
	agree: re(`(?:^comme (?:le |l')|(?:^|\s)(?:a|as|avez|ont) (?:bien |tout à fait )?raison|^(?:je )?(?:confirme|partage|rejoins)|(?:^|[^s] )suis (?:tout à fait |entièrement )?d'accord|c'est (?:vrai|exact|juste)|^(?:tout à fait|exactement|effectivement)$)`),
	denies: re(`^(?:(?:mais|et|donc|alors|bon|là|moi|franchement|honnêtement|personnellement|désolée?),? )*(?:` +
		`(?:je |j')?n'y crois (?:pas|guère|plus)(?: .{0,25})?|(?:je )?ne suis (?:donc )?pas (?:\p{L}+ (?:à fait )?)?(?:d'accord|convaincue?|sûre?|certaine?|de (?:ton|votre|cet) avis)(?: ` + frIt + `)?|(?:.{0,20} )?(?:en )?désaccord(?: ` + frIt + `)?|` +
		`c'est (?:\p{L}+ (?:simplement )?)?` + frFalse + `(?: (?:pour|dans|sur|en|à|depuis) .{0,40})?|ce n'est (?:pas|plus) (?:vrai|exact|le cas|si simple|aussi simple|sérieux)(?: (?:pour|dans|sur|en|à|depuis) .{0,40})?|(?:(?:cette|votre|ta) |l')` + frIdeas + ` est (?:\p{L}+ )?(?:` + frFalse + `|fausse|mauvaise|stupide|ridicule|dangereuse|inutile)|rien ne (?:le|la|les) (?:prouve|montre|démontre|confirme)|(?:c'est )?n'importe quoi|j'en doute(?: .{0,20})?|je n'en crois (?:rien|pas un mot)|permettez-moi d'en douter|` +
		`(?:tu as|vous avez|t'as) (?:totalement |complètement )?tort|(?:tu te trompes|vous vous trompez|tu exagères|vous exagérez)(?: ` + frIt + `)?|` +
		`je (?:suis|serais|reste|serai) ` + frHow + `(?:contre|opposée?|défavorable|hostile|sceptique)(?: ` + frIt + `)?|je m'(?:y oppose|oppose ` + frIt + `|oppose)|je (?:désapprouve|rejette|refuse|conteste|récuse|réfute)(?: ` + frIt + `)?|` +
		`je ne (?:la |le |les |l')?(?:partage|soutiens|approuve|valide|cautionne) (?:pas|absolument pas|pas du tout)(?: ` + frIt + `)?|je ne vois pas (?:bien )?(?:l'intérêt|l'utilité|le rapport)(?: .{0,40})?)$|` +
		`(?:mauvaise|fausse bonne|piètre|terrible) ` + frIdeas + `|pas (?:du tout |vraiment |forcément )?(?:une )?(?:très |si )?bonne ` + frIdeas + `|hors de question`),
	assents: re(`^(?:(?:mais|et|donc|alors|bon|là|moi|franchement|honnêtement|personnellement|oui),? )*(?:` +
		`(?:tu as|vous avez|t'as|il a|elle a) (?:bien |tout à fait |entièrement |parfaitement |totalement )?raison(?: ` + frIt + `)?|c'est (?:tout à fait |bien |parfaitement |très )?(?:vrai|exact|juste|ça|clair|sûr|certain)|je pense (?:pareil|comme (?:toi|vous)|la même chose)|` +
		`(?:.{0,40} )?je (?:suis|serais|reste) ` + frHow + `(?:pour|favorable|partante?|d'accord|de (?:ton|votre|cet) avis|du même avis)(?: ` + frIt + `)?|` +
		`(?:.{0,40} )?(?:je|j') ?(?:(?:te|vous|la|le|les|l'|y) ?)?(?:soutiens|approuve|appuie|valide|plussoie|partage|rejoins|salue|adhère|souscris|confirme)(?: (?:à fond|totalement|entièrement|pleinement|complètement|fortement|tout à fait|généreusement))?(?: ` + frIt + `)?)$|` +
		`(?:^|\s)(?:bonnes?|excellente?s?|super|belles?|chouettes?|géniales?|formidables?|brillante) ` + frIdeas + `(?:\s|$)|(?:(?:cette|votre|ta|la) |l')` + frIdeas + ` (?:est|me semble|me paraît) (?:\p{L}+ )?(?:excellente|bonne|intéressante|pertinente|géniale|sympathique|bienvenue|juste)|(?:(?:cette|votre|ta) |l')` + frIdeas + ` me (?:plaît|convient|va)`),
	grantsThat: re(`^(?:(?:c'est|il est) (?:tout à fait |bien |parfaitement )?(?:vrai|exact|juste|certain|évident|clair|indéniable)|(?:je suis |tout à fait |entièrement )*d'accord (?:pour dire |sur le fait )?|je (?:reconnais|confirme|concède|t'accorde|vous accorde)) ?(?:que |qu')(.+)$`),
	greets:     opening(`(?:re-?)?(?:bonjour|bonsoir|salut|hello|coucou|chère?s?)(?: \p{L}+){0,3}|@\S+`, `bonjour|bonsoir|salut|hello|@\S+`),
	yes: opening(`exact|exactement|vrai|juste|pareil|idem|\+ ?1|👍+|pour|carrément|clairement|totalement|parfaitement|complètement|absolument|(?:\p{L}+ ){0,3}(?:d'accord|favorable)(?: (?:avec|sur|pour) [^,;:.!]{1,40})?|(?:c'est |ce serait |quelle |voilà |et |une |très |vraiment |là )*(?:bonne|excellente?|super|belle|chouette|géniale?|formidable|intéressante?) (?:`+frIdeas+`|point)[^,;:.!]{0,40}|bien (?:vu|dit)|très juste`,
		`(?:mais |ah |ben |eh |bah )?oui|ouais|tout à fait|en effet|effectivement|certes|bien sûr|évidemment`, thanksFR),
	no: opening(`(?:mais |ah |ben |eh |bah )?non(?: merci| non)*|nan|faux|inexact|archi-?faux|contre|jamais|(?:en )?(?:total )?désaccord|n'importe quoi|absurde|ridicule|hors de question|(?:absolument |vraiment |du tout )?pas (?:d'accord|convaincue?|question|vraiment|forcément|sûr)(?: (?:avec|sur|pour) [^,;:.!]{1,40})?|(?:c'est |ce serait |quelle |voilà |et |une |très |vraiment |là )*(?:mauvaise|fausse bonne|terrible|horrible) `+frIdeas+`[^,;:.!]{0,40}`,
		`pas du tout|absolument pas|certainement pas|sûrement pas|surtout pas|mais non`,
		re(`^((?:mais |ah |ben |eh |bah )?non\s+)(?:je|j'|c'est|c'|ce|cela|ça|il|elle|on|nous|vous|tu|ils|elles|les|la|le|l'|mais|car|parce)(?:\s|\p{L}|$)`)),
	hence: re(`^(?:alors|dans ce cas|du coup|si c'est (?:vrai|le cas)|en ce cas)[\s,]+`),
	faults: re(`(?:^|\s)(?:c'est|ce serait|ce sera|(?:cela|ça|elle|il|((?:(?:cette|votre|ta) |l')` + frIdeas + `)) (?:est|serait|sera|(?:me |nous )?(?:semble|paraît|semblerait))) (?:[\p{L}']+ ){0,2}?(?:trop |irréalis|impossible|inutile|inefficace|injuste|dangereu|coûteu|hors de prix|ruineu|ingérable|intenable|utopi|une utopie|liberticide|contre-?productif|un gouffre|risqué|insuffisant|aberrant|scandaleu|honteu|inacceptable|disproportionné|irresponsable|un leurre|une impasse|un non-sens|du gaspillage|une perte de temps|une erreur|une folie|une bêtise|une catastrophe|un désastre)|` +
		`(?:ce|cela|ça) (?:n'est|ne serait|ne sera) (?:donc |vraiment |même |tout simplement )?pas (?:\p{L}+ )?(?:indispensable|nécessaire|utile|la solution|une solution|normal|juste|possible|réaliste|suffisant|raisonnable|souhaitable|efficace|une priorité|le problème|la priorité)|` +
		`(?:ça|cela) ne (?:suffi|sert|servi|march|fonctionn|chang|résou|règl|tien|prouv|veut rien dire|mène)\p{L}*(?: \p{L}+)? (?:pas|rien|à rien|jamais|guère)|^aucune? \p{L}+ ne (?:le |la |l')?(?:montre|prouve|confirme|démontre|dit)`),
	credits: re(`(?:^|\s)(?:c'est|ce serait|(?:cela|ça|((?:(?:cette|votre|ta) |l')` + frIdeas + `)) (?:est|serait|(?:me |nous )?(?:semble|paraît))) (?:(?:très|vraiment|absolument|tout à fait|même|tellement|plus que|aussi|effectivement) ){0,2}(?:utile|nécessaire|indispensable|essentiel|important|urgent|efficace|logique|souhaitable|vital|primordial|crucial|réaliste|une priorité|une nécessité|une bonne chose|la (?:meilleure |seule )?solution|la moindre des choses|du bon sens)`),
	demands: re(`(?:^|\s|')(?:faut|faudrait|faudra|doi\p{L}+|devr\p{L}+|devons|devez|conviendrait|mieux vau\p{L}+)(?:\s|$|-)|^\p{L}{3,}ons(?:-\p{L}+)?(?:\s|$)|^(?:n'|ne )?\p{L}{3,}ez(?:-\p{L}+)?\s`),
	speaks:  re(`^(?:je|j'|nous|on) ?(?:vous |te |t'|m'|me |n'ai |ne |n')?(?:signale|propos|invit|suggèr|suggér|recommand|ajoute|voudr|aimer|souhait|viens |vien |remerci|connai|renvoi|lis |ai (?:vu|lu|propos|formul|fait|rédig|déjà|aussi|moi)|avons (?:vu|lu|propos|formul|fait|rédig|déjà|aussi|ici))|^(?:vous pouvez|tu peux|voir|cf|https?:|www)(?:\s|\b|$)`),
	negates: re(`(?:^|\s)(?:pas|jamais|aucune?|sans|rien)(?:\s|$)`),
	fewer:   re(`(?:^|\s)moins(?:\s|$)`),
	common:  words("les|des|une|que|qui|est|pas|par|sur|son|ses|mes|tes|nos|vos|ces|cet|mon|ton|ont|ils|lui|moi|toi|car|non|oui|bon|bien|peu|ici|qu|lors|dès|aux|eux|été|dit|dis|suis|sera|dans|avec|pour|plus|moins|mais|sont|être|avoir|fait|faire|faut|faudrait|faudra|doit|doivent|devrait|cette|cela|tout|tous|toute|toutes|comme|aussi|même|mêmes|très|bien|sans|sous|entre|vers|chez|leur|leurs|nous|vous|elle|elles|notre|votre|autre|autres|encore|déjà|alors|donc|parce|quand|quel|quelle|peut|peuvent|serait|sera|était|avait|aurait|ceux|celle|celui|dont|trop|assez|beaucoup|jamais|toujours|rien|personne|chaque|plusieurs|certains|certaines|ainsi|depuis|pendant|avant|après|contre|selon|c'est|dire|écrit|pense|crois|accord|vrai|faux|idée|proposition|plutôt|surtout|seulement|simplement|vraiment|peut-être|bonne|mauvaise|raison|tort"),
}

var english = &cues{
	joints:       re(`\s*:\s+|(?:,|;)?\s+(?:but|because|since|except that|whereas|while)\s+|,\s+(?:so|yet|however|therefore)\s+|,\s+(?:and\s+)?|\s+and\s+`),
	contrastWord: words("but|yet|however|except that"),
	elliptic:     re(`^\s*(?:not|never)\s`),
	becauseWord:  words("because|since"),
	reason:       re(`^because\s+`),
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
	denies: re(`^(?:(?:but|and|so|then|well|sorry|frankly|honestly|personally),? )*(?:` +
		`(?:i am|i'm|i would be|i'd be) ` + enHow + `(?:against|opposed|sceptical|skeptical|not (?:\p{L}+ )?(?:convinced|in favou?r|sure|for))(?: (?:to |of |about )?` + enIt + `)?|i ` + enHow + `(?:disagree|oppose|reject|object|disapprove|doubt)(?: (?:with |to |of )?` + enIt + `)?|` +
		`i ` + enHow + `(?:do not|don't|cannot|can't|can not|could not|couldn't) ` + enHow + `(?:agree|support|endorse|approve|accept|buy|believe)(?: (?:with |of )?` + enIt + `)?|(?:that|this|it)(?:'s| is| is just| is simply) (?:\p{L}+ )?(?:` + enFalse + `|not true|not the case|nonsense|rubbish)(?: (?:for|in|on|at) .{0,40})?|(?:you are|you're) (?:\p{L}+ )?(?:wrong|mistaken)(?: .{0,20})?)$|` +
		`(?:bad|terrible|horrible|awful|stupid|poor|dreadful) ` + enIdeas + `|(?:not|unlikely|hardly|never)(?: (?:be|to|been|a|an|such|very|really|that|the|seem|sound|at|all)){0,4} (?:good|great) ` + enIdeas + `|out of the question|makes no sense`),
	assents: re(`^(?:(?:but|and|so|then|well|frankly|honestly|personally|yes|obviously),? )*(?:` +
		`(?:you are|you're) (?:\p{L}+ )?right(?: ` + enIt + `)?|(?:that|this|it)(?:'s| is) (?:(?:absolutely|quite|so|very|certainly|totally) )?(?:true|right|correct)|(?:.{0,40} )?(?:i am|i'm) ` + enHow + `(?:for|in favou?r)(?: (?:of )?` + enIt + `)?|(?:.{0,40} )?i ` + enHow + `(?:agree|support|endorse|approve|second|like|love|welcome|back)(?: (?:with |of |to )?` + enIt + `)?)$|` +
		`(?:great|good|excellent|brilliant|nice|wonderful|fantastic|amazing) ` + enIdeas + `(?:\s|$)|(?:this|your|the) ` + enIdeas + ` (?:is|sounds|seems) (?:\p{L}+ )?(?:great|good|excellent|brilliant|interesting|right)`),
	grantsThat: re(`^(?:it is|it's|that's) (?:certainly |quite |indeed )?(?:true|right|correct|clear|obvious) that (.+)$`),
	greets:     opening(`(?:hi|hello|hey|dear|good (?:morning|evening|afternoon))(?: \p{L}+){0,3}|@\S+`, `hello|hi|@\S+`),
	yes: opening(`exactly|true|right|correct|sure|same here|\+ ?1|👍+|totally|definitely|certainly|well (?:said|put)|(?:i )?(?:\p{L}+ ){0,2}agreed?(?: (?:with|on) [^,;:.!]{1,40})?|(?:it's |it is |this is |that's |that is |what |such |an? |very |really |indeed )*(?:great|good|excellent|brilliant|nice|wonderful|fantastic|amazing|interesting) (?:`+enIdeas+`|point|post)[^,;:.!]{0,40}|of course`,
		`(?:oh |ah |well )?(?:yes|yep|yeah|yup)|indeed|absolutely`, thanksEN),
	no: opening(`(?:oh |ah |well |sorry,? (?:but )?)?(?:no|nope|nah)|wrong|false|never|(?:utter |complete |total )?nonsense|rubbish|not (?:really|convinced|true|so|sure)|(?:i )?(?:\p{L}+ )?disagree(?: (?:with|on) [^,;:.!]{1,40})?|(?:it's |it is |this is |that's |that is |what |such |an? |very |really )*(?:bad|terrible|horrible|awful|stupid|dangerous|poor) `+enIdeas+`[^,;:.!]{0,40}`,
		`not at all|absolutely not|certainly not|definitely not|no way`,
		re(`^((?:oh |ah |well )?no\s+)(?:i|it|it's|that's|this is|we|you|they|he|she|the|because|but)\s`)),
	hence:   re(`^(?:then|in that case|if so)[\s,]+`),
	faults:  re(`(?:^|\s)(?:(?:it|that|this|((?:this|your) ` + enIdeas + `))(?: is|'s| would be| will be| seems| sounds| looks)) (?:\p{L}+ ){0,2}?(?:too |unrealistic|impossible|useless|ineffective|unfair|dangerous|costly|expensive|unaffordable|absurd|utopian|counter-?productive|risky|insufficient|unacceptable|irresponsible|a waste|a mistake|a disaster|unnecessary|pointless)|(?:it|that|this) (?:will|would|does|do|can|is|'s)(?: not|n't) (?:\p{L}+ )?(?:work|help|solve|change|enough|necessary|realistic|possible|the solution|a solution|feasible|the problem|fair)|^no (?:study|data|evidence) (?:shows|proves|supports|confirms)`),
	credits: re(`(?:^|\s)(?:(?:it|that|this|((?:this|your) ` + enIdeas + `))(?: is|'s| would be| seems)) (?:(?:very|really|absolutely|indeed|truly|also|so|more than) ){0,2}(?:useful|necessary|essential|important|urgent|effective|logical|desirable|vital|crucial|realistic|a priority|a necessity|the (?:only |best )?solution|common sense)`),
	demands: re(`(?:^|\s)(?:should|must|ought|needs? to|ha(?:ve|s) to|let's|let us)(?:\s|$)|^(?:do not|don't|please|stop|give|take|make|use|put|keep|allow|ban|create|add|replace)\s`),
	speaks:  re(`^(?:i|we) (?:would|have|also|just|had|may|can|will|should|want|suggest|propose|recommend|invite|add|wonder|hope|wish)(?:\s|'|$)|^(?:see|please|check|https?:|www)(?:\s|\b|$)`),
	negates: re(`(?:^|\s)(?:not|never|no|without|cannot)(?:\s|$)|n't(?:\s|$)`),
	fewer:   re(`(?:^|\s)(?:less|fewer)(?:\s|$)`),
	common:  words("the|and|for|are|was|were|not|but|you|our|its|his|her|has|had|can|may|all|any|yes|who|why|how|too|now|one|out|get|got|say|says|that|this|these|those|with|have|from|they|them|their|there|then|than|what|when|where|which|while|will|would|should|could|must|been|being|were|does|also|more|most|much|many|some|such|very|only|just|like|into|over|about|after|before|because|every|other|same|even|still|here|your|yours|ours|agree|idea|proposal|think|believe|good|right|true|wrong|really|make|need|needs|want|well|good"),
}
