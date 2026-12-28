package argumentation

import (
	"reflect"
	"slices"
	"testing"

	"elenchi/internal/snapshot"
)

func anyClaim(string) bool { return true }

func said(yes ...string) map[string]*bool {
	out := map[string]*bool{}
	for _, c := range yes {
		v := true
		if c[0] == '-' {
			c, v = c[1:], false
		}
		out[c] = &v
	}
	return out
}

func fates(v OwnView) (out []Fate) {
	for _, a := range v.Answers {
		out = append(out, a.Fate)
	}
	return out
}

// twoAnswers has a reason for each answer, the first with something taken for granted, an objection
// to the first and a reply to it.
func twoAnswers() *snapshot.Snapshot {
	s := cityCentre()
	s.Inferences = append(s.Inferences, snapshot.Inference{ID: "i-fines", Premises: []string{"fines"}, ConclusionID: "charge", Status: "VALIDATED"})
	s.Inferences[0].Premises, s.Inferences[0].Assumed = []string{"buses", "health"}, []string{"buses"}
	return s
}

// An objection that the debate takes as a limit is one for the reader too, and nobody asks them, until they say otherwise.
func TestOwnLimitOfTheDebate(t *testing.T) {
	s := twoAnswers()
	at := slices.IndexFunc(s.Conflicts, func(c snapshot.Conflict) bool { return c.ID == "c-shops" })
	s.Conflicts[at].Type = "LIMIT"
	in := OwnChoices{Agrees: said("health", "buses", "shops")}
	if v := ReadOwnView(s, in, anyClaim); v.Answers[0].Fate != FollowsLimits || v.Weigh != nil || in.Effects != nil {
		t.Errorf("a limit of the debate: %+v", v)
	}
	in.Effects = map[string]Effect{"c-shops": OwnFells}
	if v := ReadOwnView(s, in, anyClaim); v.Answers[0].Fate != SetAside {
		t.Errorf("they say otherwise: %+v", v.Answers[0])
	}
}

func TestOwnPoints(t *testing.T) {
	got := OwnPoints(twoAnswers(), anyClaim)
	at := func(claim string) int {
		return slices.IndexFunc(got, func(p OwnPoint) bool { return p.Claim == claim })
	}
	if len(got) < 2 || got[0] != (OwnPoint{Claim: "close"}) || got[1] != (OwnPoint{Claim: "charge"}) {
		t.Fatalf("the answers come first: %+v", got)
	}
	if p := got[at("health")]; p != (OwnPoint{Claim: "health", To: "close"}) {
		t.Errorf("a reason: %+v", p)
	}
	if p := got[at("shops")]; p != (OwnPoint{Claim: "shops", To: "close", Against: true}) || at("shops") < at("fines") {
		t.Errorf("an objection, after the reasons: %+v", got)
	}
}

func TestOwnFates(t *testing.T) {
	unsure := said("health", "buses")
	unsure["shops"] = nil
	for name, c := range map[string]struct {
		agrees  map[string]*bool
		effects map[string]Effect
		want    Fate
	}{
		"nothing said":                      {nil, nil, StillOpen},
		"half a reason":                     {said("health"), nil, StillOpen},
		"what it takes for granted refused": {said("health", "-buses"), nil, Unsupported},
		"an objection not asked":            {said("health", "buses"), nil, Doubtful},
		"an objection they know nothing of": {unsure, nil, Doubtful},
		"an objection refused":              {said("health", "buses", "-shops"), nil, Follows},
		"an objection agreed with":          {said("health", "buses", "shops"), nil, Doubtful},
		"a limit":                           {said("health", "buses", "shops"), map[string]Effect{"c-shops": OwnLimits}, FollowsLimits},
		"unsure of its effect":              {said("health", "buses", "shops"), map[string]Effect{"c-shops": OwnUnsure}, Doubtful},
		"set aside":                         {said("health", "buses", "shops"), map[string]Effect{"c-shops": OwnFells}, SetAside},
		"an effect without the objection":   {said("health", "buses", "-shops"), map[string]Effect{"c-shops": OwnFells}, Follows},
		"the objection falls to a reply":    {said("health", "buses", "shops", "survey"), map[string]Effect{"c-shops": OwnFells, "c-survey": OwnFells}, Follows},
	} {
		if got := ReadOwnView(twoAnswers(), OwnChoices{Agrees: c.agrees, Effects: c.effects}, anyClaim); got.Answers[0].Fate != c.want || got.Answers[1].Fate != StillOpen {
			t.Errorf("%s: %v, want %s", name, fates(got), c.want)
		}
	}
}

// Somebody who agrees with everything is asked about each answer, then what each objection does.
func TestOwnQuestions(t *testing.T) {
	s, in := twoAnswers(), OwnChoices{Lean: "charge", Agrees: map[string]*bool{}, Effects: map[string]Effect{}}
	yes := true
	var asked []string
	for range 20 {
		v := ReadOwnView(s, in, anyClaim)
		if v.Weigh != nil {
			asked = append(asked, "weigh "+v.Weigh.ID)
			in.Effects[v.Weigh.ID] = OwnLimits
			continue
		}
		if v.Next == nil {
			break
		}
		if v.Next.ReplyTo != nil {
			asked = append(asked, "reply to "+v.Next.ReplyTo.To)
		}
		asked = append(asked, v.Next.Claim)
		in.Agrees[v.Next.Claim] = &yes
	}
	if want := []string{"fines", "health", "buses", "shops", "weigh c-shops", "reply to shops", "survey", "weigh c-survey"}; !reflect.DeepEqual(asked, want) {
		t.Errorf("asked %q", asked)
	}
	v := ReadOwnView(s, in, anyClaim)
	if want := []Fate{FollowsLimits, Follows}; !reflect.DeepEqual(fates(v), want) || v.Replies[0].Effect != OwnLimits {
		t.Errorf("at the end: %+v", v)
	}
	// Without the objection, the answer still follows: it is no hinge, unlike each part of its reason.
	if want := []Hinge{{"health", "close", Unsupported}, {"buses", "close", Unsupported}, {"fines", "charge", Unsupported}}; !reflect.DeepEqual(v.Hinges, want) {
		t.Errorf("hinges = %+v", v.Hinges)
	}

	in = OwnChoices{Agrees: said("-fines", "-buses")}
	if v = ReadOwnView(s, in, anyClaim); v.Next != nil || !reflect.DeepEqual(fates(v), []Fate{Unsupported, Unsupported}) {
		t.Errorf("without any reason left: %+v", v)
	}
}

func TestOwnUndercut(t *testing.T) {
	s := twoAnswers()
	s.Conflicts = []snapshot.Conflict{{ID: "c-air", Kind: "UNDERCUT", SourceStatementID: "air", TargetInferenceID: "i-health", Status: "VALIDATED"}}
	in := OwnChoices{Agrees: said("health", "buses", "-fines")}
	v := ReadOwnView(s, in, anyClaim)
	if v.Answers[0].Fate != Follows || v.Next == nil || v.Next.Claim != "air" || v.Next.ReplyTo.Of != "i-health" || v.Next.ReplyTo.To != "health" {
		t.Fatalf("an objection to the reasoning: %+v", v)
	}
	in.Agrees = said("health", "buses", "-fines", "air")
	in.Effects = map[string]Effect{"c-air": OwnFells}
	if v = ReadOwnView(s, in, anyClaim); v.Answers[0].Fate != Unsupported || v.Weigh != nil {
		t.Errorf("once it fells the reasoning: %+v", v)
	}
}

func TestOwnUnreadable(t *testing.T) {
	v := ReadOwnView(twoAnswers(), OwnChoices{}, func(c string) bool { return !slices.Contains([]string{"buses", "shops"}, c) })
	if len(v.Answers[0].Reasons) != 0 || len(v.Answers[0].Objections) != 0 || v.Next == nil || v.Next.Claim != "fines" {
		t.Errorf("with claims that nobody can read: %+v", v)
	}
}

// Claims that object to each other in a circle do not keep the reading going.
func TestOwnCircle(t *testing.T) {
	s := twoAnswers()
	s.Conflicts = append(s.Conflicts, snapshot.Conflict{ID: "c-back", Kind: "REBUT", SourceStatementID: "shops", TargetStatementID: "survey", Status: "VALIDATED"},
		snapshot.Conflict{ID: "c-air", Kind: "REBUT", SourceStatementID: "survey", TargetStatementID: "health", Status: "VALIDATED"})
	fells := map[string]Effect{"c-shops": OwnFells, "c-survey": OwnFells, "c-back": OwnFells, "c-air": OwnFells}
	ReadOwnView(s, OwnChoices{Agrees: said("health", "buses", "shops", "survey"), Effects: fells}, anyClaim)
}
