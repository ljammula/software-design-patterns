package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestComparisonIsAValidSpec(t *testing.T) {
	if err := compare.Validate(pattern{}.Comparison()); err != nil {
		t.Fatal(err)
	}
}

// armOf is one case's arm: lookups per view, writes per notice, store operations, largest burst.
func armOf(lookups, writes, total, burst int64) compare.Arm {
	return compare.Arm{Correct: true, Acked: 1, Attempted: 1, Values: []int64{lookups, writes, total, burst}}
}

// oneCase builds a case and its two arms. 6 views are asked. With the town of the example (10 copies), pushing
// pays: 10 < 2 x 6.
func oneCase() ([]compare.Case, []compare.Arm, []compare.Arm) {
	c := compare.Case{ID: "x", Seed: 1, Params: []compare.Param{{Name: paramBig, Value: 10}, {Name: paramReads, Value: 1}}}
	return []compare.Case{c}, []compare.Arm{armOf(3, 1, 100, 1)}, []compare.Arm{armOf(1, 20, 90, 70)}
}

func TestClaimAcceptsOneLookupAgreeingRuleAndBurst(t *testing.T) {
	cases, without, with := oneCase()
	// 30 notices, 1 view each: copies written are 61 x 30 ish, far above 2 x 30, so the rule says copying does not pay.
	without[0], with[0] = armOf(3, 1, 100, 1), armOf(1, 61, 2000, 70)
	if ok, s := claim(cases)(without, with); !ok {
		t.Fatalf("%s", s)
	}
}

func TestClaimRejectsEachWayItCanFail(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(without, with *compare.Arm)
	}{
		{"views still need several lookups", func(_, w *compare.Arm) { *w = armOf(2, 61, 2000, 70) }},
		{"the result disagrees with the rule (copying should lose, but wins)", func(wo, w *compare.Arm) { *w = armOf(1, 61, wo.Values[2]-1, 70) }},
		{"no extra burst", func(_, w *compare.Arm) { *w = armOf(1, 61, 2000, 1) }},
	}
	for _, c := range cases {
		cs, without, with := oneCase()
		without[0], with[0] = armOf(3, 1, 100, 1), armOf(1, 61, 2000, 70)
		c.mutate(&without[0], &with[0])
		if ok, _ := claim(cs)(without, with); ok {
			t.Errorf("%s: claim accepted", c.name)
		}
	}
}

func TestClaimNeedsEveryCase(t *testing.T) {
	cases, without, with := oneCase()
	cases = append(cases, cases[0])
	if ok, _ := claim(cases)(without, with); ok {
		t.Fatal("a claim over fewer arms than cases was accepted")
	}
}

func TestPushPaysWhenCopiesAreFewerThanTwiceTheViews(t *testing.T) {
	cfg := exampleConfig(true) // 10 copies written, 6 views
	if !pushPays(cfg) {
		t.Fatal("10 copies against 6 views should pay")
	}
	cfg.Reads = cfg.Reads[:5] // 5 views: 10 copies against 2 x 5, a tie, which does not pay
	if pushPays(cfg) {
		t.Fatal("a tie was counted as paying")
	}
	cfg.Reads = cfg.Reads[:4]
	if pushPays(cfg) {
		t.Fatal("10 copies against 4 views should not pay")
	}
}

func TestWorkloadGivesEveryChannelThreeNoticesAndReadsAfterEach(t *testing.T) {
	notices, reads := drawWorkload(5, 10)
	perChannel := make([]int, channels)
	for _, n := range notices {
		perChannel[n.Channel]++
	}
	for c, n := range perChannel {
		if n != 3 {
			t.Errorf("channel %d has %d notices", c, n)
		}
	}
	if len(notices) != noticeCount || len(reads) != noticeCount*10 {
		t.Fatalf("%d notices, %d reads", len(notices), len(reads))
	}
	for i, r := range reads {
		n := notices[i/10]
		if r.At < n.At+readAfterMs || r.At >= n.At+readAfterMs+10 || r.Subscriber < 0 || r.Subscriber >= subscribers {
			t.Fatalf("read %d: %+v after notice at %d", i, r, n.At)
		}
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 36 || cs[0].ID != "b010-r001-1" || cs[35].ID != "b200-r100-4" || cs[0].Seed != firstSeed || cs[35].Seed != firstSeed+35 {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
}

func TestEventCapMakesTheArmAnError(t *testing.T) {
	c := (pattern{}).Comparison().Cases[0]
	capped := armFor(c, true, 5)
	if capped.Err == "" || capped.Events != 5 {
		t.Fatalf("%+v", capped)
	}
	if free := armFor(c, true, 0); free.Err != "" || free.Events <= 5 {
		t.Fatalf("%+v", free)
	}
}

func TestEveryViewIsCorrectAndCopyingLosesWhereViewsAreRare(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Claim == nil || !r.Claim.OK {
		t.Fatalf("claim: %+v", r.Claim)
	}
	if r.Arms.With.All.Correct != r.Arms.With.All.Cases || r.Arms.Without.All.Correct != r.Arms.Without.All.Cases {
		t.Error("an arm showed a wrong inbox")
	}
	for _, p := range r.Params {
		for _, row := range p.Rows {
			switch {
			case p.Name == paramReads && row.Value == 1 && !row.Loses:
				t.Error("copying did not lose on store operations at 1 view per notice")
			case p.Name == paramReads && row.Value == 100 && row.Loses:
				t.Error("copying lost on store operations at 100 views per notice")
			case p.Name == paramBig && !row.Loses:
				t.Errorf("copying did not lose on the largest burst at %d followers", row.Value)
			}
		}
	}
}
