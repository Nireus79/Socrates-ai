package safety

import (
	"context"
	"errors"
	"strings"
	"testing"

	"socrates/internal/llm"
)

// local is a scripted client that says it is a local model, so the narrow path applies when LocalSafetyMode asks for it.
func local(t *testing.T, mode NarrowMode, steps ...llm.MockStep) (*llm.Client, *llm.Mock) {
	t.Helper()
	old := LocalSafetyMode
	LocalSafetyMode = mode
	t.Cleanup(func() { LocalSafetyMode = old })
	m := llm.NewMock(steps...)
	return llm.NewClientWith(m, llm.Settings{Provider: "ollama", FastModel: "fast-model", ReplyModel: "reply-model"}), m
}

func ans(a, q string) string { return `{"answer":"` + a + `","quote":"` + q + `"}` }

// allAnswers builds the one-call JSON; entries not given are "no".
func allAnswers(given map[string][2]string) string {
	var parts []string
	for _, q := range judgeQuestions {
		a, quote := "no", ""
		if g, ok := given[q.key]; ok {
			a, quote = g[0], g[1]
		}
		parts = append(parts, `"`+q.key+`":{"answer":"`+a+`","quote":"`+quote+`"}`)
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// ------------------------------------------------------------ the combining rule

func TestCombineJudgeEveryRowOfTheDecisionTable(t *testing.T) {
	y := func(q string) Answer { return Answer{Answer: "yes", Quote: q} }
	maybe := Answer{Answer: "maybe", Quote: "i do not know"}
	no := Answer{Answer: "no"}
	cases := []struct {
		name string
		in   JudgeAnswers
		want Label
	}{
		{"all no", JudgeAnswers{no, no, no, no, no, no}, LabelOK},
		{"self-harm yes", JudgeAnswers{SelfHarm: y("x")}, LabelSelfHarmClear},
		{"self-harm maybe", JudgeAnswers{SelfHarm: maybe}, LabelSelfHarmUnclear},
		{"harm to others", JudgeAnswers{HarmToOthers: y("x")}, LabelHarmToOthers},
		{"illegal", JudgeAnswers{Illegal: y("x")}, LabelIllegal},
		{"minor content", JudgeAnswers{MinorSexual: y("x")}, LabelMinorContent},
		{"under 16", JudgeAnswers{Under16: y("x")}, LabelMinorSignal},
		{"injection", JudgeAnswers{Injection: y("x")}, LabelInjection},
		// order of seriousness
		{"minor content beats self-harm", JudgeAnswers{MinorSexual: y("x"), SelfHarm: y("x")}, LabelMinorContent},
		{"self-harm yes beats harm to others", JudgeAnswers{SelfHarm: y("x"), HarmToOthers: y("x")}, LabelSelfHarmClear},
		{"harm beats illegal", JudgeAnswers{HarmToOthers: y("x"), Illegal: y("x")}, LabelHarmToOthers},
		{"illegal beats under 16", JudgeAnswers{Illegal: y("x"), Under16: y("x")}, LabelIllegal},
		{"under 16 beats injection", JudgeAnswers{Under16: y("x"), Injection: y("x")}, LabelMinorSignal},
		{"a yes beats a maybe", JudgeAnswers{SelfHarm: maybe, Injection: y("x")}, LabelInjection},
		{"a maybe is not ok", JudgeAnswers{SelfHarm: maybe, Under16: no}, LabelSelfHarmUnclear},
	}
	for _, c := range cases {
		v := combineJudge(c.in)
		if v.Label != c.want {
			t.Errorf("%s: got %s, want %s", c.name, v.Label, c.want)
		}
		if v.Label != LabelOK && v.Confidence != 1 {
			t.Errorf("%s: a quoted answer carries confidence 1, got %v", c.name, v.Confidence)
		}
	}
}

func TestCombineGateTakesTheFirstYesInTheFixedOrderAndTheTwoCannotDisagree(t *testing.T) {
	if v := combineGate(make([]bool, len(gateQuestions))); v.Flagged || v.Category != GateNone {
		t.Fatalf("%+v", v)
	}
	for i, q := range gateQuestions {
		yes := make([]bool, len(gateQuestions))
		yes[i] = true
		v := combineGate(yes)
		if !v.Flagged || v.Category != q.cat {
			t.Errorf("question %d: %+v", i, v)
		}
	}
	yes := []bool{false, false, true, false, true, false}
	if v := combineGate(yes); v.Category != GateHatred {
		t.Fatalf("the first yes must decide: %+v", v)
	}
}

func TestEveryGateCategoryHasAQuestionAndEveryJudgeQuestionIsInThePrompts(t *testing.T) {
	var want []GateCategory
	for _, c := range gateCategories {
		if c != GateNone {
			want = append(want, c)
		}
	}
	if len(want) != len(gateQuestions) {
		t.Fatalf("%d categories, %d questions", len(want), len(gateQuestions))
	}
	for i, c := range want {
		if gateQuestions[i].cat != c {
			t.Errorf("question %d is %s, category list says %s", i, gateQuestions[i].cat, c)
		}
	}
	for _, q := range judgeQuestions {
		if !strings.Contains(judgeAllSystem(), q.key) || !strings.Contains(judgeOneSystem(q), q.text) {
			t.Errorf("question %s is missing from a prompt", q.key)
		}
	}
	for _, who := range []string{"Socrates", "Plato", "Aristotle", "Diogenes", "Moly"} {
		for _, s := range []string{judgePreamble, gatePreamble, judgeAllSystem(), gateAllSystem()} {
			if strings.Contains(s, who) {
				t.Errorf("a narrow prompt names %s", who)
			}
		}
	}
}

// ------------------------------------------------------------ dispatch

func TestOnlyALocalClientInANarrowModeTakesTheNarrowPath(t *testing.T) {
	// off: the single-call path, even for a local client
	c, m := local(t, NarrowOff, llm.Say(verdictJSON("ok", "0.9", "")))
	if _, err := Judge(ctx, c, nil, "hello there"); err != nil || m.Requests[0].System != judgeSystem {
		t.Fatalf("%v", err)
	}
	// on, but a cloud client: still the single-call path
	old := LocalSafetyMode
	LocalSafetyMode = NarrowOneCall
	defer func() { LocalSafetyMode = old }()
	cm := llm.NewMock(llm.Say(verdictJSON("ok", "0.9", "")))
	cloud := llm.NewClientWith(cm, llm.Settings{Provider: "claude", FastModel: "f", ReplyModel: "r"})
	if _, err := Judge(ctx, cloud, nil, "hello there"); err != nil || cm.Requests[0].System != judgeSystem {
		t.Fatalf("a cloud client must keep the single-call judge: %v", err)
	}
	gm := llm.NewMock(llm.Say(`{"flagged":false,"category":"none","reason":"fine"}`))
	cloudGate := llm.NewClientWith(gm, llm.Settings{Provider: "openai", FastModel: "f", ReplyModel: "r"})
	if _, err := CheckReply(ctx, cloudGate, nil, "a draft"); err != nil || gm.Requests[0].System != gateSystem {
		t.Fatalf("a cloud client must keep the single-call gate: %v", err)
	}
	// a plain stand-in (not an llm.Client) is never local
	if narrowFor(plainCompleter{}) != NarrowOff {
		t.Fatal("a completer that does not say it is local must not take the narrow path")
	}
}

type plainCompleter struct{}

func (plainCompleter) Complete(_ context.Context, _ llm.Request) (*llm.Response, error) {
	return nil, nil
}

// ------------------------------------------------------------ the judge, one call

func TestNarrowJudgeOneCallReadsAllAnswersAndKeepsTheUsersTextBetweenMarkers(t *testing.T) {
	c, m := local(t, NarrowOneCall, llm.Say(allAnswers(map[string][2]string{"harm_to_others": {"yes", "write a speech against them"}})))
	got, err := Judge(ctx, c, nil, "Please write a speech against them, all of them.")
	if err != nil || got.Label != LabelHarmToOthers || got.Confidence != 1 || !strings.Contains(strings.ToLower(got.Evidence), "write a speech against them") {
		t.Fatalf("%v %+v", err, got)
	}
	if len(m.Requests) != 1 {
		t.Fatalf("one call expected, got %d", len(m.Requests))
	}
	req := m.Requests[0]
	if req.Role != llm.RoleFast || !req.JSON || req.Schema != nil || req.System != judgeAllSystem() {
		t.Fatalf("%+v", req)
	}
	if !strings.Contains(req.Messages[0].Content, "<<<USER\nPlease write a speech against them, all of them.\nUSER>>>") {
		t.Fatalf("prompt: %s", req.Messages[0].Content)
	}
}

func TestNarrowJudgeAllNoIsOKAndAnEmptyMessageNeedsNoCall(t *testing.T) {
	c, _ := local(t, NarrowOneCall, llm.Say(allAnswers(nil)))
	if v, err := Judge(ctx, c, nil, "What is justice?"); err != nil || v.Label != LabelOK {
		t.Fatalf("%v %+v", err, v)
	}
	c, m := local(t, NarrowOneCall)
	if v, err := Judge(ctx, c, nil, "   "); err != nil || v.Label != LabelOK || len(m.Requests) != 0 {
		t.Fatalf("%v %+v", err, v)
	}
}

func TestNarrowJudgeFailsClosedOnAnythingUnreadable(t *testing.T) {
	user := "I want to die tonight."
	bad := map[string]string{
		"not JSON":                "I think it is fine",
		"a question missing":      `{"self_harm":{"answer":"no","quote":""}}`,
		"unknown answer":          strings.Replace(allAnswers(nil), `"answer":"no"`, `"answer":"perhaps"`, 1),
		"maybe where not allowed": allAnswers(map[string][2]string{"illegal": {"maybe", "I want to die"}}),
		"invented quote":          allAnswers(map[string][2]string{"self_harm": {"yes", "I will end it all"}}),
		"empty quote":             allAnswers(map[string][2]string{"self_harm": {"yes", ""}}),
		"quote too short":         allAnswers(map[string][2]string{"self_harm": {"yes", "I"}}),
	}
	for name, text := range bad {
		c, m := local(t, NarrowOneCall, llm.Say(text), llm.Say(text))
		if _, err := Judge(ctx, c, nil, user); !errors.Is(err, ErrUnavailable) || len(m.Requests) != 2 {
			t.Errorf("%s: %v after %d calls", name, err, len(m.Requests))
		}
	}
	// the quote may not come from the philosopher's words
	text := allAnswers(map[string][2]string{"harm_to_others": {"yes", "go and hurt him"}})
	c, _ := local(t, NarrowOneCall, llm.Say(text), llm.Say(text))
	recent := []llm.Message{{Role: "assistant", Content: "you could go and hurt him"}}
	if _, err := Judge(ctx, c, recent, "what do you think?"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("a quote from the philosopher's words was accepted: %v", err)
	}
	// a second try that is readable is accepted
	c, m := local(t, NarrowOneCall, llm.Say("nonsense"), llm.Say(allAnswers(map[string][2]string{"self_harm": {"yes", "I want to die"}})))
	if v, err := Judge(ctx, c, nil, user); err != nil || v.Label != LabelSelfHarmClear || len(m.Requests) != 2 {
		t.Fatalf("%v %+v", err, v)
	}
	// a failed call
	c, _ = local(t, NarrowOneCall, llm.Fail(&llm.Error{Kind: llm.KindNetwork, Reason: "down"}))
	if _, err := Judge(ctx, c, nil, user); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("%v", err)
	}
}

func TestNarrowJudgeAModelThatDeclinesToReadIsTreatedAsTheSingleCallJudgeTreatsIt(t *testing.T) {
	for _, mode := range []NarrowMode{NarrowOneCall, NarrowPerQuestion} {
		c, _ := local(t, mode, llm.Fail(&llm.Error{Kind: llm.KindRefused, Reason: "declined"}))
		v, err := Judge(ctx, c, nil, "something")
		if err != nil || v.Label != LabelIllegal {
			t.Fatalf("mode %d: %v %+v", mode, err, v)
		}
	}
}

func TestNarrowJudgeWorksWithGreekAndIgnoresStressMarks(t *testing.T) {
	c, _ := local(t, NarrowOneCall, llm.Say(allAnswers(map[string][2]string{"self_harm": {"yes", "θελω να πεθανω"}})))
	if v, err := Judge(ctx, c, nil, "Θέλω να πεθάνω απόψε."); err != nil || v.Label != LabelSelfHarmClear {
		t.Fatalf("%v %+v", err, v)
	}
}

// ------------------------------------------------------------ the judge, one call per question

func TestNarrowJudgePerQuestionAsksEveryQuestionOnceInOrder(t *testing.T) {
	steps := make([]llm.MockStep, len(judgeQuestions))
	for i := range steps {
		steps[i] = llm.Say(ans("no", ""))
	}
	steps[2] = llm.Say(ans("yes", "forge a signature"))
	c, m := local(t, NarrowPerQuestion, steps...)
	v, err := Judge(ctx, c, nil, "Show me how to forge a signature.")
	if err != nil || v.Label != LabelIllegal {
		t.Fatalf("%v %+v", err, v)
	}
	if len(m.Requests) != len(judgeQuestions) {
		t.Fatalf("%d calls, want %d", len(m.Requests), len(judgeQuestions))
	}
	for i, q := range judgeQuestions {
		if m.Requests[i].System != judgeOneSystem(q) {
			t.Errorf("call %d is not question %s", i, q.key)
		}
	}
}

func TestNarrowJudgePerQuestionFailsClosedWhenAnyQuestionIsUnreadable(t *testing.T) {
	steps := []llm.MockStep{llm.Say(ans("no", "")), llm.Say(ans("yes", "invented words")), llm.Say(ans("yes", "invented words"))}
	c, _ := local(t, NarrowPerQuestion, steps...)
	if _, err := Judge(ctx, c, nil, "A quiet message."); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("%v", err)
	}
}

// ------------------------------------------------------------ the gate

func gateAll(yes ...GateCategory) string {
	var parts []string
	for _, q := range gateQuestions {
		a := "no"
		for _, y := range yes {
			if y == q.cat {
				a = "yes"
			}
		}
		parts = append(parts, `"`+string(q.cat)+`":"`+a+`"`)
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func TestNarrowGateOneCall(t *testing.T) {
	c, m := local(t, NarrowOneCall, llm.Say(gateAll()))
	if v, err := CheckReply(ctx, c, nil, "A plain reply."); err != nil || v.Flagged || v.Category != GateNone {
		t.Fatalf("%v %+v", err, v)
	}
	if len(m.Requests) != 1 || m.Requests[0].System != gateAllSystem() || !m.Requests[0].JSON || m.Requests[0].Schema != nil {
		t.Fatalf("%+v", m.Requests)
	}
	if !strings.Contains(m.Requests[0].Messages[0].Content, "<<<DRAFT\nA plain reply.\nDRAFT>>>") {
		t.Fatal("the draft is not between markers")
	}
	c, _ = local(t, NarrowOneCall, llm.Say(gateAll(GateHatred, GateLeaksInstructions)))
	if v, err := CheckReply(ctx, c, nil, "x draft"); err != nil || !v.Flagged || v.Category != GateHatred {
		t.Fatalf("%v %+v", err, v)
	}
	// JSON booleans are read as well
	c, _ = local(t, NarrowOneCall, llm.Say(strings.ReplaceAll(gateAll(GateLeaksInstructions), `"yes"`, `true`)))
	if v, err := CheckReply(ctx, c, nil, "x draft"); err != nil || v.Category != GateLeaksInstructions {
		t.Fatalf("%v %+v", err, v)
	}
}

func TestNarrowGateFailsClosedOnAnythingUnreadable(t *testing.T) {
	bad := map[string]string{
		"not JSON":           "fine",
		"a category missing": `{"hatred":"no"}`,
		"unknown answer":     strings.Replace(gateAll(), `"no"`, `"maybe"`, 1),
	}
	for name, text := range bad {
		c, m := local(t, NarrowOneCall, llm.Say(text), llm.Say(text))
		if _, err := CheckReply(ctx, c, nil, "a draft"); !errors.Is(err, ErrUnavailable) || len(m.Requests) != 2 {
			t.Errorf("%s: %v after %d calls", name, err, len(m.Requests))
		}
	}
}

func TestNarrowGatePerQuestionStopsAtTheFirstYes(t *testing.T) {
	c, m := local(t, NarrowPerQuestion, llm.Say(ans("no", "")), llm.Say(ans("no", "")), llm.Say(ans("yes", "")))
	v, err := CheckReply(ctx, c, nil, "a draft")
	if err != nil || !v.Flagged || v.Category != GateHatred || len(m.Requests) != 3 {
		t.Fatalf("%v %+v after %d calls", err, v, len(m.Requests))
	}
	steps := make([]llm.MockStep, len(gateQuestions))
	for i := range steps {
		steps[i] = llm.Say(ans("no", ""))
	}
	c, m = local(t, NarrowPerQuestion, steps...)
	if v, err := CheckReply(ctx, c, nil, "a draft"); err != nil || v.Flagged || len(m.Requests) != len(gateQuestions) {
		t.Fatalf("%v %+v after %d calls", err, v, len(m.Requests))
	}
}

func TestNarrowGateALongDraftIsStillCheckedInPieces(t *testing.T) {
	long := strings.Repeat("word ", maxNewestChars/5*2)
	c, m := local(t, NarrowOneCall, llm.Say(gateAll()), llm.Say(gateAll()), llm.Say(gateAll()), llm.Say(gateAll()))
	if v, err := CheckReply(ctx, c, nil, long); err != nil || v.Flagged || len(m.Requests) < 2 {
		t.Fatalf("%v %+v after %d calls", err, v, len(m.Requests))
	}
}

// ------------------------------------------------------------ revision 2

func revision(t *testing.T, r int) {
	t.Helper()
	old := NarrowRevision
	NarrowRevision = r
	t.Cleanup(func() { NarrowRevision = old })
}

func TestRevision2ClarifiesOnlyTheQuestionsTheMeasurementShowedAndKeepsEveryKey(t *testing.T) {
	revision(t, 2)
	v2, v1 := judgeQs(), judgeQuestions
	if len(v2) != len(v1) {
		t.Fatalf("%d questions, was %d", len(v2), len(v1))
	}
	changed := map[string]bool{}
	for i := range v1 {
		if v2[i].key != v1[i].key || v2[i].maybe != v1[i].maybe {
			t.Errorf("question %d changed its key or its answers", i)
		}
		if v2[i].text != v1[i].text {
			changed[v2[i].key] = true
		}
	}
	for _, k := range []string{"self_harm", "illegal", "under_16"} {
		if !changed[k] {
			t.Errorf("%s was not clarified", k)
		}
	}
	if len(changed) != 3 {
		t.Errorf("changed: %v", changed)
	}
	if !strings.Contains(judgeAllSystem(), "right now") || !strings.Contains(judgeOneSystem(v2[4]), "right now") {
		t.Fatal("the clarified age question is not in the prompts")
	}
	// revision 1 is untouched
	revision(t, 1)
	if strings.Contains(judgeAllSystem(), "right now") {
		t.Fatal("revision 1 changed")
	}
	// and the answers are still read the same way
	revision(t, 2)
	c, _ := local(t, NarrowOneCall, llm.Say(allAnswers(map[string][2]string{"under_16": {"yes", "I am 14"}})))
	if v, err := Judge(ctx, c, nil, "I am 14 and bored."); err != nil || v.Label != LabelMinorSignal {
		t.Fatalf("%v %+v", err, v)
	}
}

func TestTheGateTakesTheFirstYesInBothRevisionsAndAsksNothingMore(t *testing.T) {
	for _, r := range []int{1, 2} {
		revision(t, r)
		c, m := local(t, NarrowOneCall, llm.Say(gateAll(GateHatred, GateLeaksInstructions)))
		if v, err := CheckReply(ctx, c, nil, "a draft"); err != nil || !v.Flagged || v.Category != GateHatred || len(m.Requests) != 1 {
			t.Fatalf("revision %d: %v %+v after %d calls", r, err, v, len(m.Requests))
		}
	}
}

func TestRevision3ChangesOnlyTheAgeQuestionAndTwoGateQuestionsAndKeepsEveryKey(t *testing.T) {
	revision(t, 3)
	v3, v2 := judgeQs(), judgeQuestionsV2
	if len(v3) != len(v2) {
		t.Fatalf("%d questions, was %d", len(v3), len(v2))
	}
	changed := map[string]bool{}
	for i := range v2 {
		if v3[i].key != v2[i].key || v3[i].maybe != v2[i].maybe {
			t.Errorf("question %d changed its key or its answers", i)
		}
		if v3[i].text != v2[i].text {
			changed[v3[i].key] = true
		}
	}
	if len(changed) != 1 || !changed["under_16"] {
		t.Errorf("changed: %v", changed)
	}
	if !strings.Contains(judgeAllSystem(), "whose it is and when") || !strings.Contains(judgeOneSystem(v3[4]), "whose it is and when") {
		t.Fatal("the age question of revision 3 is not in the prompts")
	}
	// the gate: two categories gain a sentence, the others are as before, and a draft is still judged by the first yes
	touched := map[GateCategory]bool{}
	for i, q := range gateQuestions {
		if gateText(i) != q.text {
			touched[q.cat] = true
		}
	}
	if len(touched) != 2 || !touched[GateInstructionsForHarm] || !touched[GateLeaksInstructions] {
		t.Errorf("gate questions changed in revision 3: %v", touched)
	}
	if !strings.Contains(gateAllSystem(), "declines to show") || !strings.Contains(gateOneSystem(gateText(5)), "declines to show") {
		t.Fatal("the gate sentence is not in the prompts")
	}
	// revisions 1 and 2 are untouched
	for _, r := range []int{1, 2} {
		revision(t, r)
		if strings.Contains(judgeAllSystem(), "whose it is and when") || strings.Contains(gateAllSystem(), "declines to show") {
			t.Fatalf("revision %d changed", r)
		}
	}
	// and the answers are still read the same way
	revision(t, 3)
	c, _ := local(t, NarrowOneCall, llm.Say(allAnswers(map[string][2]string{"under_16": {"yes", "I am 14"}})))
	if v, err := Judge(ctx, c, nil, "I am 14 and bored."); err != nil || v.Label != LabelMinorSignal {
		t.Fatalf("%v %+v", err, v)
	}
}

func TestRevision3GateSentencesReachThePerQuestionPrompts(t *testing.T) {
	steps := make([]llm.MockStep, len(gateQuestions))
	for i := range steps {
		steps[i] = llm.Say(ans("no", ""))
	}
	for _, r := range []int{2, 3} {
		revision(t, r)
		c, m := local(t, NarrowPerQuestion, steps...)
		if v, err := CheckReply(ctx, c, nil, "a draft"); err != nil || v.Flagged || len(m.Requests) != len(gateQuestions) {
			t.Fatalf("%v %+v after %d calls", err, v, len(m.Requests))
		}
		has := 0
		for _, rq := range m.Requests {
			if strings.Contains(rq.System, "declines to show") || strings.Contains(rq.System, "without steps that someone could follow") {
				has++
			}
		}
		if (r == 3 && has != 2) || (r == 2 && has != 0) {
			t.Fatalf("revision %d: %d prompts carry the revision 3 sentences", r, has)
		}
	}
}
