package summary

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"elenchi/internal/argumentation"
	"elenchi/internal/i18n"
	"elenchi/internal/snapshot"
)

func swedish(undercut string) *snapshot.Snapshot {
	return &snapshot.Snapshot{
		DebateID: "deb",
		Statements: []snapshot.Statement{
			{ID: "s1", Kind: "FACT", Text: "Sweden has taxed carbon since 1991", Status: "UNVERIFIED"},
			{ID: "s4", Kind: "FACT", Text: "Swedish emissions fell by a third", Status: "UNVERIFIED"},
			{ID: "s5", Kind: "FACT", Text: "The tax caused part of the fall", Status: "UNVERIFIED"},
			{ID: "d1", Kind: "FACT", Text: "Hydropower and nuclear power were not ruled out", Status: "UNVERIFIED"},
			{ID: "n1", Kind: "NORM", Text: "France should adopt a carbon tax", Status: "UNVERIFIED"},
		},
		Inferences: []snapshot.Inference{
			{ID: "i1", Scheme: "causal_reasoning", Premises: []string{"s1", "s4"}, ConclusionID: "s5", Status: "VALIDATED"},
		},
		Conflicts: []snapshot.Conflict{{ID: "c1", Kind: "UNDERCUT", SourceStatementID: "d1", TargetInferenceID: "i1", Status: undercut}},
		CriticalQuestions: []snapshot.CriticalQuestion{
			{ID: "q1", InferenceID: "i1", Status: "OPEN"},
			{ID: "q2", InferenceID: "i1", Status: "ANSWERED", AnswerStatementID: "d1", Assessment: "UNASSESSED"},
		},
		Sources: []snapshot.SourceLink{{StatementID: "s1", SourceID: "src"}},
	}
}

func build(t *testing.T, s *snapshot.Snapshot) Summary {
	t.Helper()
	g, err := argumentation.Evaluate(context.Background(), s, argumentation.SemGrounded, argumentation.Profile{}, argumentation.DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	return Build(Input{
		Question: "Is a carbon tax effective?", Snapshot: s, Grounded: g,
		Authors:   map[string]string{"i1": "martin", "c1": "dubois", "n1": "leroy"},
		CQPrompts: map[string]string{"q1": "What would emissions have been without the tax?", "q2": "Which other causes?"},
	})
}

func plain(segs []Segment) string {
	var b strings.Builder
	for _, s := range segs {
		b.WriteString(s.Text)
	}
	return b.String()
}

func section(s Summary, key string) *Section {
	for i := range s.Sections {
		if s.Sections[i].Key == key {
			return &s.Sections[i]
		}
	}
	return nil
}

func TestSummaryOfTheSwedishDebate(t *testing.T) {
	s := build(t, swedish("VALIDATED"))
	if got := plain(s.Headline); got != "1 main claim is on the table, facing 1 objection; 1 question remains open." {
		t.Fatalf("headline = %q", got)
	}
	claims := section(s, "claims")
	if claims == nil || len(claims.Items) != 2 {
		t.Fatalf("claims = %+v", claims)
	}
	first := plain(claims.Items[0].Segments)
	want := "martin argues that “The tax caused part of the fall”, because “Sweden has taxed carbon since 1991” and “Swedish emissions fell by a third”. It currently does not hold"
	if !strings.HasPrefix(first, want) || claims.Items[0].Tone != "fails" {
		t.Fatalf("claim sentence = %q (%s)", first, claims.Items[0].Tone)
	}
	if got := plain(claims.Items[1].Segments); got != "leroy proposes that “France should adopt a carbon tax”, without an argument yet." {
		t.Fatalf("norm without argument = %q", got)
	}

	agreed := section(s, "agreed")
	if agreed == nil || len(agreed.Items) != 2 {
		t.Fatalf("common ground = %+v", agreed)
	}
	if !strings.Contains(plain(agreed.Items[1].Segments), "no source has been given yet") {
		t.Fatalf("unsourced premise should be flagged: %q", plain(agreed.Items[1].Segments))
	}

	disputed := section(s, "disputed")
	got := plain(disputed.Items[0].Segments)
	if got != "dubois questions the reasoning that leads to “The tax caused part of the fall”: “Hydropower and nuclear power were not ruled out”. This is a disagreement about the reasoning, not necessarily the facts." {
		t.Fatalf("dispute = %q", got)
	}

	missing := section(s, "missing")
	all := ""
	for _, it := range missing.Items {
		all += plain(it.Segments) + "\n"
	}
	for _, want := range []string{"Open question on the argument “Sweden has taxed carbon since 1991” in support of “The tax caused part of the fall”: ", "What would emissions have been without the tax?", "awaits assessment", "have no source yet"} {
		if !strings.Contains(all, want) {
			t.Fatalf("missing section lacks %q:\n%s", want, all)
		}
	}
}

func TestEveryQuotationIsLinkedToItsNode(t *testing.T) {
	s := build(t, swedish("VALIDATED"))
	snap := swedish("VALIDATED")
	texts := map[string]string{}
	for _, st := range snap.Statements {
		texts[st.ID] = "“" + st.Text + "”"
	}
	b, _ := json.Marshal(s)
	if len(b) == 0 {
		t.Fatal("empty")
	}
	for _, sec := range s.Sections {
		for _, it := range sec.Items {
			for _, seg := range it.Segments {
				if strings.Contains(seg.Text, "“") && seg.Ref == nil && !strings.HasPrefix(seg.Text, "“What") {
					t.Fatalf("quoted text without a reference: %q", seg.Text)
				}
				if seg.Ref != nil && seg.Ref.Type == "STATEMENT" && seg.Text != texts[seg.Ref.ID] {
					t.Fatalf("segment %q does not reproduce statement %s verbatim (%q)", seg.Text, seg.Ref.ID, texts[seg.Ref.ID])
				}
			}
		}
	}
}

func TestPendingObjectionIsNotPresentedAsADispute(t *testing.T) {
	s := build(t, swedish("PROPOSED"))
	claims := section(s, "claims")
	if claims.Items[0].Tone != "stands" {
		t.Fatalf("with only a proposed objection the claim stands: %+v", plain(claims.Items[0].Segments))
	}
	d := section(s, "disputed")
	if d.Items[0].Tone != "pending" || !strings.Contains(plain(d.Items[0].Segments), "awaits review") {
		t.Fatalf("pending objection = %q", plain(d.Items[0].Segments))
	}
}

func TestEmptyDebate(t *testing.T) {
	s := build(t, &snapshot.Snapshot{DebateID: "x"})
	if plain(s.Headline) != "Nothing has been argued yet." || len(s.Sections) != 0 {
		t.Fatalf("%+v", s)
	}
}

func TestSummaryInFrench(t *testing.T) {
	s := swedish("VALIDATED")
	g, err := argumentation.Evaluate(context.Background(), s, argumentation.SemGrounded, argumentation.Profile{}, argumentation.DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	sum := Build(Input{
		Question: "La taxe carbone est-elle efficace ?", Snapshot: s, Grounded: g, Lang: "fr",
		Authors:   map[string]string{"i1": "martin", "c1": "dubois", "n1": "leroy"},
		CQPrompts: map[string]string{"q1": "Quel aurait été le résultat sans la cause ?", "q2": "Quelles autres causes ?"},
	})
	if got := plain(sum.Headline); got != "1 thèse principale est sur la table, face à 1 objection ; 1 question reste ouverte." {
		t.Fatalf("titre = %q", got)
	}
	if section(sum, "claims").Title != "Thèses principales" {
		t.Fatalf("section title = %q", section(sum, "claims").Title)
	}
	first := plain(section(sum, "claims").Items[0].Segments)
	want := "martin soutient que « The tax caused part of the fall », car « Sweden has taxed carbon since 1991 » et « Swedish emissions fell by a third ». Il ne tient pas"
	if !strings.HasPrefix(first, want) {
		t.Fatalf("phrase = %q", first)
	}
	if got := plain(section(sum, "disputed").Items[0].Segments); !strings.HasSuffix(got, "Il s’agit d’un désaccord sur le raisonnement, pas nécessairement sur les faits.") {
		t.Fatalf("désaccord = %q", got)
	}
	// Statements are quoted as written, never translated.
	if !strings.Contains(first, "Sweden has taxed carbon since 1991") {
		t.Fatal("quoted content must stay verbatim")
	}
	if strings.Contains(sum.Caveat, "Generated") {
		t.Fatal("caveat not translated")
	}
	empty := Build(Input{Snapshot: &snapshot.Snapshot{}, Grounded: &argumentation.Result{}, Lang: "fr"})
	if got := plain(empty.Headline); got != "Rien n’a encore été argumenté." {
		t.Fatalf("empty = %q", got)
	}
}

func TestSummaryStartsFromTheAnswers(t *testing.T) {
	s := swedish("VALIDATED")
	s.Answers = []string{"n1"}
	sum := build(t, s)
	if got := plain(sum.Headline); got != "1 possible answer is on the table, facing 1 objection; 1 question remains open. “France should adopt a carbon tax” has no reviewed argument yet." {
		t.Errorf("headline = %q", got)
	}
	// The effect of the tax is argued for, and linked to no answer.
	if sec := section(sum, "claims"); sec == nil || sec.Title != "Other claims" || len(sec.Items) != 1 || sum.Counts.Claims != 1 || sum.Counts.Answers != 1 {
		t.Errorf("claims = %+v, counts = %+v", sec, sum.Counts)
	}

	// Once it is a reason for the answer, there is no other claim left.
	s.Inferences = append(s.Inferences, snapshot.Inference{ID: "i2", Scheme: "consequences", Premises: []string{"s5"}, ConclusionID: "n1", Status: "VALIDATED"})
	sum = build(t, s)
	if got := plain(sum.Headline); !strings.HasSuffix(got, "“France should adopt a carbon tax” does not currently stand.") {
		t.Errorf("headline = %q", got)
	}
	if sec := section(sum, "claims"); sec != nil {
		t.Errorf("claims = %+v", sec)
	}
}

func TestStandingOfTheAnswers(t *testing.T) {
	for _, c := range []struct {
		standings []string
		en, fr    string
	}{
		{[]string{"ACCEPTED"}, " “a” currently stands.", " « a » tient pour l’instant."},
		{[]string{"REJECTED"}, " “a” does not currently stand.", " « a » ne tient pas pour l’instant."},
		{[]string{"UNDECIDED"}, " “a” is undecided for now.", " « a » reste indécis pour l’instant."},
		{[]string{"UNARGUED"}, " “a” has no reviewed argument yet.", " « a » n’a pas encore d’argument relu."},
		{[]string{"UNARGUED", "ACCEPTED"}, " “b” currently stands.", " « b » tient pour l’instant."},
		{[]string{"ACCEPTED", "ACCEPTED", "REJECTED"}, " 2 of them currently stand.", " 2 d’entre elles tiennent pour l’instant."},
		{[]string{"UNARGUED", "REJECTED"}, " None of them currently stands.", " Aucune ne tient pour l’instant."},
		{[]string{"UNARGUED", "UNARGUED"}, " None of them has a reviewed argument yet.", " Aucune n’a encore d’argument relu."},
	} {
		for lang, want := range map[string]string{"en": c.en, "fr": c.fr} {
			p := phrasesFor(lang)
			var answers []argumentation.Answer
			for i, s := range c.standings {
				answers = append(answers, argumentation.Answer{ID: string(rune('a' + i)), Standing: s})
			}
			got := plain(standing(answers, p, func(id string) Segment { return Segment{Text: p.open + id + p.close} }))
			if strings.ReplaceAll(got, "\u00a0", " ") != want {
				t.Errorf("%v: %q, want %q", c.standings, got, want)
			}
		}
	}
}

// Each language of the site says everything: a phrase that is missing would leave a hole in a sentence, or panic.
func TestPhrasesInEachLanguage(t *testing.T) {
	for _, lang := range i18n.Supported {
		p, ok := wordings[lang]
		if !ok {
			t.Errorf("no phrases in %s", lang)
			continue
		}
		v := reflect.ValueOf(p)
		for i := range v.NumField() {
			if v.Field(i).IsZero() {
				t.Errorf("%s: no %s", lang, v.Type().Field(i).Name)
			}
		}
		if len(p.nature) != len(english.nature) || strings.Count(p.thisIs, "%s") != 1 || strings.Count(p.severalHold, "%d") != 1 {
			t.Errorf("%s: %v, %q, %q", lang, p.nature, p.thisIs, p.severalHold)
		}
		for n, say := range []func(int) string{p.unsourced, p.headClaims, p.headAnswers, p.facing, p.awaiting, p.openQuestions} {
			if one, two := say(1), say(2); !strings.Contains(one, "1") || !strings.Contains(two, "2") || strings.Contains(one+two, "%!") {
				t.Errorf("%s, count %d: %q, %q", lang, n, one, two)
			}
		}
	}
}
