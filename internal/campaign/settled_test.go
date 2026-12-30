package campaign

import (
	"slices"
	"strings"
	"testing"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
)

const (
	inIstanbul = `{"type":"city","in":["İstanbul"]}`
	inAnkara   = `{"type":"city","in":["Ankara"]}`
	cart30     = `{"type":"abandoned_cart","within_days":30}`
	cart90     = `{"type":"abandoned_cart","within_days":90}`
	spent2000  = `{"type":"total_spent","min":2000}`

	keepEarlier = `{"question":"changed","option":"earlier"}`
	useNew      = `{"question":"changed","option":"new"}`
)

func conditions(list ...string) string { return "[" + strings.Join(list, ",") + "]" }

// afterFirstRound has the city from the brief, the selected cart of 30 days, and an
// own text about the spending that needs another analysis.
func afterFirstRound(t *testing.T) *conversation {
	c := newConversation(t)
	if r := c.answer(submit("round-1", q1a+","+q2text+","+offerNone+","+without)); r != nil {
		t.Fatalf("an own text needs another analysis, got %+v", r)
	}
	return c
}

// The LLM reads the brief again in every round and can forget or change something.
// The audience must never change without the marketer.
func TestLaterAnalysisAgainstSettledConditions(t *testing.T) {
	for name, tt := range map[string]struct {
		analysis     string
		earlier, new string // empty: nothing is asked
		rule         string // without a question
	}{
		"the same":                  {analysis: conditions(cart30, inIstanbul, spent2000), rule: conditions(cart30, inIstanbul, spent2000)},
		"selection forgotten":       {analysis: conditions(inIstanbul, spent2000), rule: conditions(cart30, inIstanbul, spent2000)},
		"something new":             {analysis: conditions(inIstanbul, cart30, spent2000, `{"type":"signed_up","within_days":7}`), rule: conditions(inIstanbul, cart30, spent2000, `{"type":"signed_up","within_days":7}`)},
		"selection changed":         {analysis: conditions(inIstanbul, cart90, spent2000), earlier: conditions(cart30, inIstanbul, spent2000), new: conditions(cart90, inIstanbul, spent2000)},
		"brief condition forgotten": {analysis: conditions(cart30, spent2000), earlier: conditions(cart30, inIstanbul, spent2000), new: conditions(cart30, spent2000)},
		"brief condition changed":   {analysis: conditions(inAnkara, cart30), earlier: conditions(cart30, inIstanbul), new: conditions(cart30, inAnkara)},
		"both at once":              {analysis: conditions(cart90, spent2000), earlier: conditions(cart30, inIstanbul, spent2000), new: conditions(cart90, spent2000)},
		"everything forgotten":      {analysis: `[]`, earlier: conditions(cart30, inIstanbul), new: conditions(cart30)},
	} {
		t.Run(name, func(t *testing.T) {
			c := afterFirstRound(t)
			r := c.receive("round-2", output(tt.analysis, noOffer, women), false)
			if tt.earlier == "" {
				c.wantRule(r, segment.Segment, tt.rule)
				return
			}
			if r != nil {
				t.Fatalf("resolved without asking: %+v", r)
			}
			c.wantQuestions("changed")
			q := c.Current.Questions[0]
			if q.Kind != AboutAudience || q.Code != ConditionsChanged || q.Recommended != nil {
				t.Errorf("got %+v", q)
			}
			c.wantRule(c.answer(submit("round-2", keepEarlier)), segment.Segment, tt.earlier)

			c = afterFirstRound(t)
			c.receive("round-2", output(tt.analysis, noOffer, women), false)
			c.wantRule(c.answer(submit("round-2", useNew)), segment.Segment, tt.new)
		})
	}
}

// jsonb returns {"in": ["İstanbul"], "type": "city"} for what we stored as
// {"type":"city","in":["İstanbul"]}. Compared as text, the marketer was asked to
// choose between two identical audiences.
func TestSameConditionsAfterPostgres(t *testing.T) {
	c := afterFirstRound(t)
	if got, want := string(c.Decisions.Settled[1].Condition), inIstanbul; got == want {
		t.Fatalf("the dialog did not go through jsonb: %s", got)
	}
	c.wantRule(c.receive("round-2", output(conditions(inIstanbul, cart30), noOffer, women), false), segment.Segment, conditions(inIstanbul, cart30))
}

// A selection stays one in every later round, also if the analysis in between
// repeated it or left it out. Otherwise the marketer would be asked about it again.
func TestSelectionStaysOneInEveryRound(t *testing.T) {
	for _, second := range []string{conditions(inIstanbul, cart30), conditions(inIstanbul)} {
		c := afterFirstRound(t)
		c.receive("round-2", output(second, noOffer, women, spentQuestion), false)
		c.wantQuestions("q1")
		c.answer(submit("round-2", `{"question":"q1","text":"en az 2000"}`))
		c.wantRule(c.receive("round-3", output(conditions(inIstanbul, spent2000), noOffer, women), false), segment.Segment, conditions(cart30, inIstanbul, spent2000))
	}
}

// Without the only condition, the new analysis would select everyone. That must be
// said, and it needs the same explicit answer as always.
func TestLosingTheOnlyConditionIsNotAllCustomersSilently(t *testing.T) {
	start := func() *conversation {
		c := &conversation{T: t, brief: "İstanbul'a yüzde elliye varan indirim"}
		c.receive("round-1", output(istanbul, unclearOffer, `[]`), false)
		c.answer(submit("round-1", `{"question":"offer","text":"olsun"}`))
		c.receive("round-2", output(`[]`, noOffer, `[]`), false)
		c.wantQuestions("changed")
		return c
	}
	c := start()
	if _, err := c.try(submit("round-2", useNew)); err == nil {
		t.Error("an empty rule was accepted")
	}
	c.wantRule(c.answer(submit("round-2", keepEarlier)), segment.Segment, istanbul)
	c = start()
	if o := c.Current.Questions[0].option("all"); o.Code != EveryCustomer {
		t.Errorf("got option %+v", o)
	}
	c.wantRule(c.answer(submit("round-2", `{"question":"changed","option":"all"}`)), segment.AllCustomers, `[]`)
}

// The third analysis is the last one, so a conflict in it must be solved without
// another call.
func TestConflictInTheLastRound(t *testing.T) {
	start := func() *conversation {
		c := afterFirstRound(t)
		c.receive("round-2", output(conditions(inIstanbul, cart30), noOffer, women, spentQuestion), false)
		if r := c.answer(submit("round-2", `{"question":"q1","text":"en az 2000"}`)); r != nil {
			t.Fatalf("got %+v", r)
		}
		c.receive("round-3", output(conditions(cart90, spent2000), noOffer, women), false)
		c.wantQuestions("changed")
		if c.Current.Round != maxRounds {
			t.Fatalf("got round %d", c.Current.Round)
		}
		return c
	}
	c := start()
	if _, err := c.try(submit("round-3", `{"question":"changed","text":"60 gün"}`)); err == nil || err.Error() != "invalid answers: last_round in changed" {
		t.Errorf("own text: got error %v", err)
	}
	c.wantRule(c.answer(submit("round-3", keepEarlier)), segment.Segment, conditions(cart30, inIstanbul, spent2000))
	c = start()
	c.wantRule(c.answer(submit("round-3", useNew)), segment.Segment, conditions(cart90, spent2000))
	c = start()
	c.wantRule(c.answer(submitRule("round-3", ``, segmentOf(conditions(inAnkara)))), segment.Segment, conditions(inAnkara))
}

// What the marketer decided about a conflict is a selection like any other.
func TestDecisionAboutAConflictStays(t *testing.T) {
	next := func(answer, analysis string) (*conversation, *Resolution) {
		c := afterFirstRound(t)
		c.receive("round-2", output(conditions(cart90), noOffer, women, spentQuestion), false)
		c.wantQuestions("changed", "q1")
		c.answer(submit("round-2", answer+`,{"question":"q1","text":"en az 2000"}`))
		return c, c.receive("round-3", output(analysis, noOffer, women), false)
	}
	c, r := next(keepEarlier, conditions(spent2000))
	c.wantRule(r, segment.Segment, conditions(cart30, inIstanbul, spent2000))
	c, r = next(useNew, conditions(spent2000))
	c.wantRule(r, segment.Segment, conditions(cart90, spent2000))

	// The city was dropped on purpose, but it is still in the brief.
	c, r = next(useNew, conditions(inIstanbul, cart90, spent2000))
	if r != nil {
		t.Fatalf("the city came back without a question: %+v", r)
	}
	c.wantQuestions("changed")
	c.wantRule(c.answer(submit("round-3", keepEarlier)), segment.Segment, conditions(cart90, spent2000))

	// An own text about the conflict decides nothing yet, so nothing gets lost.
	c, _ = next(`{"question":"changed","text":"60 gün olsun"}`, conditions(spent2000))
	c.wantQuestions("changed")
	c.wantRule(c.answer(submit("round-3", keepEarlier)), segment.Segment, conditions(cart30, inIstanbul, spent2000))
}

func TestNewQuestionAboutASettledCondition(t *testing.T) {
	// The same words of the brief: the new answer replaces the old one completely.
	c := afterFirstRound(t)
	c.receive("round-2", output(istanbul, noOffer, women, cartQuestion), false)
	c.wantQuestions("q1")
	c.wantRule(c.answer(submit("round-2", q1b)), segment.Segment,
		conditions(inIstanbul, `{"type":"added_to_cart","within_days":30}`, `{"type":"not_purchased","within_days":30}`))

	// An own text is no new selection, so the old one still counts.
	c = afterFirstRound(t)
	c.receive("round-2", output(istanbul, noOffer, women, cartQuestion), false)
	c.answer(submit("round-2", `{"question":"q1","text":"emin değilim"}`))
	c.wantRule(c.receive("round-3", output(istanbul, noOffer, women), false), segment.Segment, conditions(cart30, inIstanbul))

	// Other words: an option that does not mention the cart must not remove it.
	other := `{"text":"Who else?","quote":"çok harcayan","options":[{"label":"A","detail":"","conditions":[` + spent2000 + `]},{"label":"B","detail":"","conditions":[{"type":"abandoned_cart","within_days":7}]}],"recommendation":null}`
	for option, want := range map[string]string{q1a: conditions(cart30, inIstanbul, spent2000), q1b: conditions(inIstanbul, `{"type":"abandoned_cart","within_days":7}`)} {
		c = afterFirstRound(t)
		c.receive("round-2", output(istanbul, noOffer, women, other), false)
		c.wantQuestions("q1")
		c.wantRule(c.answer(submit("round-2", option)), segment.Segment, want)
	}
}

// An invented quote is dropped. Two missing quotes are not the same words, so the
// city from the brief must stay in the option that does not mention it.
func TestMissingQuotesAreNotTheSameWords(t *testing.T) {
	const question = `{"text":"Who?","quote":"","options":[{"label":"A","detail":"","conditions":[` + inAnkara + `]},{"label":"B","detail":"","conditions":[{"type":"signed_up","within_days":7}]}],"recommendation":null}`
	c := afterFirstRound(t)
	c.receive("round-2", output(conditions(cart30, spent2000), noOffer, women, question), false)
	c.wantQuestions("q1")
	c.wantRule(c.answer(submit("round-2", q1b)), segment.Segment, conditions(cart30, inIstanbul, spent2000, `{"type":"signed_up","within_days":7}`))
}

// The question is about the settled condition itself, so adding it to both options
// would leave no choice.
func TestQuestionAboutKeepingACondition(t *testing.T) {
	const question = `{"text":"Only with a cart?","quote":"müşterilere","options":[{"label":"No cart needed","detail":"","conditions":[]},{"label":"With a cart","detail":"","conditions":[` + cart30 + `]}],"recommendation":null}`
	for option, want := range map[string]string{q1a: conditions(inIstanbul, spent2000), q1b: conditions(cart30, inIstanbul, spent2000)} {
		c := afterFirstRound(t)
		c.receive("round-2", output(conditions(inIstanbul, spent2000), noOffer, women, question), false)
		c.wantQuestions("q1")
		c.wantRule(c.answer(submit("round-2", option)), segment.Segment, want)
	}
}

// A condition that was only added to an option does not belong to the words of that
// question. Asking about them again must not remove it.
func TestAddedConditionKeepsItsOwnWords(t *testing.T) {
	question := func(second string) string {
		return `{"text":"Who?","quote":"çok harcayan","options":[{"label":"A","detail":"","conditions":[` + inAnkara + `]},{"label":"B","detail":"","conditions":[` + second + `]}],"recommendation":null}`
	}
	c := afterFirstRound(t)
	c.receive("round-2", output(conditions(cart30), noOffer, women, question(spent2000)), true)
	c.answer(submit("round-2", q1b+`,{"question":"confirm","text":"emin değilim"}`))
	c.receive("round-3", output(conditions(cart30), noOffer, women, question(`{"type":"total_spent","min":3000}`)), false)
	c.wantRule(c.answer(submit("round-3", q1b)), segment.Segment, conditions(cart30, inIstanbul, `{"type":"total_spent","min":3000}`))
}

// An analysis can be repeated, for example after a timeout. The second one must
// see the same decisions as the first.
func TestRepeatedAnalysisSeesTheSameDecisions(t *testing.T) {
	c := afterFirstRound(t)
	c.receive("round-2", output(conditions(inAnkara), noOffer, women), false)
	c.wantQuestions("changed")
	c.wantRule(c.receive("round-2-again", output(conditions(inIstanbul), noOffer, women), false), segment.Segment, conditions(cart30, inIstanbul))
}

func TestManualRuleReplacesSelections(t *testing.T) {
	c := newConversation(t)
	c.answer(submitRule("round-1", `{"question":"offer","text":"olsun"},`+without, segmentOf(conditions(inAnkara))))
	c.wantRule(c.receive("round-2", output(conditions(cart90), noOffer, women), false), segment.Segment, conditions(inAnkara))

	// The next analysis must not be told the selections the rule replaced.
	c = afterFirstRound(t)
	c.receive("round-2", output(istanbul, noOffer, women, spentQuestion), false)
	c.answer(submitRule("round-2", ``, segmentOf(conditions(inAnkara))))
	if in := c.AnalysisInput(c.brief); in.Settled != nil {
		t.Errorf("got settled conditions %s", in.Settled)
	}
}

func TestNextAnalysisKnowsWhatIsSettled(t *testing.T) {
	c := afterFirstRound(t)
	in := c.AnalysisInput(c.brief)
	if got := rule(t, segment.Segment, string(in.Settled)); !got.Equal(rule(t, segment.Segment, conditions(cart30, inIstanbul))) {
		t.Errorf("got %s", in.Settled)
	}
	if in := (Dialog{}).AnalysisInput("x"); in.Settled != nil {
		t.Errorf("before the first round: got %s", in.Settled)
	}
}

// Three questions with three options and a conflict are the most there can be. The
// conflict is one question, however many conditions changed.
func TestMostCombinations(t *testing.T) {
	question := func(quote, kind, field string, values ...string) string {
		var options []string
		for _, v := range values {
			options = append(options, `{"label":"`+v+`","detail":"","conditions":[{"type":"`+kind+`","`+field+`":`+v+`}]}`)
		}
		return `{"text":"T","quote":"` + quote + `","options":[` + strings.Join(options, ",") + `],"recommendation":null}`
	}
	c := afterFirstRound(t)
	c.receive("round-2", output(conditions(inAnkara, cart90), noOffer, women,
		question("çok", "total_spent", "min", "1", "2", "3"),
		question("kadın", "signed_up", "within_days", "1", "2", "3"),
		question("ürün", "purchased", "within_days", "1", "2", "3")), false)
	c.wantQuestions("changed", "q1", "q2", "q3")
	combinations, err := c.Current.Combinations()
	if err != nil || len(combinations) != MaxCombinations || MaxCombinations != 54 {
		t.Fatalf("got %d combinations, error %v", len(combinations), err)
	}
	answered := c.Dialog
	for i, combination := range combinations {
		if slices.ContainsFunc(combinations[:i], func(other Combination) bool { return other.Rule.Equal(combination.Rule) }) {
			t.Errorf("%v: the same rule twice", combination.Choice)
		}
		var answers []string
		for question, option := range combination.Choice {
			answers = append(answers, `{"question":"`+question+`","option":"`+option+`"}`)
		}
		c.Dialog = answered
		if r := c.answer(submit("round-2", strings.Join(answers, ","))); r == nil || !r.Rule.Equal(combination.Rule) {
			t.Errorf("%v: got %+v, want %+v", combination.Choice, r, combination.Rule)
		}
	}
}

func TestCombinationsOfAConflictWithAllCustomers(t *testing.T) {
	c := &conversation{T: t, brief: "İstanbul'a yüzde elliye varan indirim"}
	c.receive("round-1", output(istanbul, unclearOffer, `[]`), false)
	c.answer(submit("round-1", `{"question":"offer","text":"olsun"}`))
	c.receive("round-2", output(`[]`, noOffer, `[]`), false)
	combinations, err := c.Current.Combinations()
	if err != nil || len(combinations) != 2 {
		t.Fatalf("got %+v, error %v", combinations, err)
	}
	for _, combination := range combinations {
		want := rule(t, segment.Segment, istanbul)
		if combination.Choice["changed"] == "all" {
			want = rule(t, segment.AllCustomers, `[]`)
		}
		if !combination.Rule.Equal(want) {
			t.Errorf("%v: got %+v", combination.Choice, combination.Rule)
		}
	}
}

// The marketer chose "after the cart addition" and not "no purchase at all". If the
// LLM comes back with the other reading, both together would be a third audience.
func TestRejectedReadingDoesNotComeBackSilently(t *testing.T) {
	const added, notPurchased = `{"type":"added_to_cart","within_days":30}`, `{"type":"not_purchased","within_days":30}`
	for answer, want := range map[string]string{
		keepEarlier: conditions(cart30, inIstanbul, spent2000),
		useNew:      conditions(cart30, inIstanbul, spent2000, added, notPurchased),
	} {
		c := afterFirstRound(t)
		c.receive("round-2", output(conditions(inIstanbul, added, notPurchased, spent2000), noOffer, women), false)
		c.wantQuestions("changed")
		c.wantRule(c.answer(submit("round-2", answer)), segment.Segment, want)
	}
}

// One of the combinations has no conditions at all. It is not offered as a count,
// and answering it is an error and not "all customers".
func TestCombinationWithoutConditions(t *testing.T) {
	const optional = `{"text":"T","quote":"","options":[{"label":"Any","detail":"","conditions":[]},{"label":"A lot","detail":"","conditions":[{"type":"total_spent","min":3000}]}],"recommendation":null}`
	c := &conversation{T: t, brief: "İstanbul'a yüzde elliye varan indirim"}
	c.receive("round-1", output(istanbul, unclearOffer, `[]`), false)
	c.answer(submit("round-1", `{"question":"offer","text":"olsun"}`))
	c.receive("round-2", output(`[]`, noOffer, `[]`, spentQuestion), false)
	c.answer(submit("round-2", useNew+`,{"question":"q1","text":"emin değilim"}`))
	c.receive("round-3", output(istanbul, noOffer, `[]`, optional), false)
	c.wantQuestions("changed", "q1")
	if combinations, err := c.Current.Combinations(); err != nil || len(combinations) != 3 {
		t.Errorf("got %+v, error %v", combinations, err)
	}
	if r, err := c.try(submit("round-3", keepEarlier+","+q1a)); err == nil || err.Error() != "invalid answers: empty_rule in conditions" {
		t.Errorf("got %+v, error %v", r, err)
	}
	c.wantRule(c.answer(submit("round-3", useNew+","+q1a)), segment.Segment, istanbul)
}

// Accepting to ignore one group must not accept another one.
func TestAcceptedCriteriaAreComparedAsAWhole(t *testing.T) {
	for next, asked := range map[string]bool{
		"exclude non VIP  customers": false,
		"vip customers":              true,
		"VIP":                        true,
	} {
		c := &conversation{T: t, brief: "İstanbul, exclude non vip customers, yüzde elliye varan"}
		c.receive("round-1", output(istanbul, unclearOffer, `["exclude non vip customers"]`), false)
		c.answer(submit("round-1", without+`,{"question":"offer","text":"olsun"}`))
		c.receive("round-2", output(istanbul, noOffer, `["`+next+`"]`), false)
		if got := c.Current != nil; got != asked {
			t.Errorf("%q: asked is %v, want %v", next, got, asked)
		}
	}
}

func TestDuplicatePercentagesGiveOneOption(t *testing.T) {
	c := &conversation{T: t, brief: "İstanbul'a %20'ye varan, evet %20'ye varan indirim"}
	c.receive("x", output(istanbul, `{"type":"unclear","evidence":"%20'ye varan"}`, `[]`), false)
	c.wantQuestions("offer")
	if o := c.Current.Questions[0].Options; len(o) != 2 || o[0].ID != "flat_20" || o[1].ID != "none" {
		t.Errorf("got options %+v", o)
	}
}
