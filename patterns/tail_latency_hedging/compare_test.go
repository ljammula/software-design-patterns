package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func armOf(p50, p99, calls int64) compare.Arm {
	return compare.Arm{Correct: true, Acked: 1, Attempted: 1, Values: []int64{p50, p99, calls}}
}

// twoCases is one covered case (k=5, 10 stalls per thousand) and one not covered (k=1, 1 per thousand).
func twoCases() []compare.Case {
	return []compare.Case{
		{ID: "a", Params: []compare.Param{{Name: paramK, Value: 5}, {Name: paramSlow, Value: 10}}},
		{ID: "b", Params: []compare.Param{{Name: paramK, Value: 1}, {Name: paramSlow, Value: 1}}},
	}
}

func TestClaimAcceptsHalvedP99AndFewExtraCalls(t *testing.T) {
	without := []compare.Arm{armOf(30, 400, 12000), armOf(30, 40, 12000)}
	with := []compare.Arm{armOf(30, 200, 12600), armOf(30, 40, 12400)}
	if ok, s := claim(twoCases())(without, with); !ok || !strings.Contains(s, "1 of 1 cases") {
		t.Fatalf("%v %s", ok, s)
	}
}

func TestClaimRejectsAP99ThatIsNotHalved(t *testing.T) {
	without := []compare.Arm{armOf(30, 400, 12000), armOf(30, 40, 12000)}
	with := []compare.Arm{armOf(30, 201, 12600), armOf(30, 40, 12400)}
	if ok, _ := claim(twoCases())(without, with); ok {
		t.Fatal("a p99 just over half was accepted")
	}
}

func TestClaimRejectsTooManyExtraCalls(t *testing.T) {
	without := []compare.Arm{armOf(30, 400, 12000), armOf(30, 40, 12000)}
	with := []compare.Arm{armOf(30, 100, 12000+12*101), armOf(30, 40, 12000)}
	if ok, _ := claim(twoCases())(without, with); ok {
		t.Fatal("101 extra calls per thousand was accepted")
	}
	with[0] = armOf(30, 100, 12000+12*100)
	if ok, _ := claim(twoCases())(without, with); !ok {
		t.Fatal("100 extra calls per thousand was rejected")
	}
}

func TestClaimNeedsACoveredCase(t *testing.T) {
	only := twoCases()[1:]
	if ok, _ := claim(only)([]compare.Arm{armOf(30, 40, 12000)}, []compare.Arm{armOf(30, 20, 12000)}); ok {
		t.Fatal("a claim over no covered case was accepted")
	}
}

func TestCoveredNamesTheCasesWhereP99IsSetByAStall(t *testing.T) {
	cases := []struct {
		k, slow int64
		want    bool
	}{
		{1, 10, false}, {5, 1, false}, {20, 1, false}, {5, 10, true}, {20, 10, true}, {5, 50, false}, {20, 50, false},
	}
	for _, c := range cases {
		if covered(c.k, c.slow) != c.want {
			t.Errorf("k=%d slow=%d: covered = %v", c.k, c.slow, !c.want)
		}
	}
}

func TestPercentileIsNearestRank(t *testing.T) {
	v := make([]int64, 100)
	for i := range v {
		v[i] = int64(100 - i)
	}
	if percentile(v, 50) != 50 || percentile(v, 99) != 99 || percentile(v, 100) != 100 || percentile(nil, 99) != 0 {
		t.Fatalf("%d %d %d", percentile(v, 50), percentile(v, 99), percentile(v, 100))
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 36 || cs[0].ID != "k01-s01-1" || cs[35].ID != "k20-s50-4" || cs[0].Seed != 3001 || cs[35].Seed != 3036 {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	for _, c := range cs {
		cfg := configFor(c, true)
		if cfg.Requests*cfg.K != totalCalls || !cfg.Hedge || configFor(c, false).Hedge {
			t.Errorf("%s: %+v", c.ID, cfg)
		}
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

func TestHedgingHalvesP99WhereClaimedAndCostsCallsEverywhere(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Claim == nil || !r.Claim.OK {
		t.Fatalf("claim: %+v", r.Claim)
	}
	if r.Arms.With.All.Correct != r.Arms.With.All.Cases || r.Arms.Without.All.Correct != r.Arms.Without.All.Cases {
		t.Error("an arm left a page unfinished")
	}
	calls := func(a compare.ArmReport) int64 { return a.All.Metrics[2].Min }
	if calls(r.Arms.With) <= calls(r.Arms.Without) {
		t.Errorf("hedging made no extra calls: %d against %d", calls(r.Arms.With), calls(r.Arms.Without))
	}
}

func TestHedgingDoesNotHalveP99WhereStallsAreCommonOnBothCopies(t *testing.T) {
	c := compare.Case{ID: "x", Seed: 9, Params: []compare.Param{{Name: paramK, Value: 20}, {Name: paramSlow, Value: 50}}}
	without, with := armFor(c, false, 0), armFor(c, true, 0)
	if with.Values[1]*2 <= without.Values[1] {
		t.Fatalf("p99 halved at 50 stalls per thousand and 20 lookups: %d against %d", with.Values[1], without.Values[1])
	}
	if with.Values[1] >= without.Values[1] {
		t.Fatalf("hedging made p99 worse: %d against %d", with.Values[1], without.Values[1])
	}
}

func TestEveryCoveredPointHasAtLeastFourCases(t *testing.T) {
	type point struct{ k, slow int64 }
	points := []point{}
	counts := []int{}
	for _, c := range (pattern{}).Comparison().Cases {
		k, _ := c.Param(paramK)
		s, _ := c.Param(paramSlow)
		if !covered(k, s) {
			continue
		}
		at := slices.Index(points, point{k, s})
		if at < 0 {
			points, counts, at = append(points, point{k, s}), append(counts, 0), len(points)
		}
		counts[at]++
	}
	if len(points) != 2 {
		t.Fatalf("covered points: %v", points)
	}
	for i, n := range counts {
		if n < 4 {
			t.Errorf("point %v has %d cases", points[i], n)
		}
	}
}

func TestWideClaimCountsEveryCaseWithFiveOrMoreLookups(t *testing.T) {
	cases := append(twoCases(), compare.Case{ID: "c", Params: []compare.Param{{Name: paramK, Value: 20}, {Name: paramSlow, Value: 50}}})
	without := []compare.Arm{armOf(30, 400, 12000), armOf(30, 40, 12000), armOf(30, 400, 12000)}
	with := []compare.Arm{armOf(30, 100, 12400), armOf(30, 40, 12400), armOf(30, 300, 12900)}
	ok, s := claim(cases)(without, with)
	if !ok || !strings.Contains(s, "Over the 2 cases with 5 or more lookups per "+
		"page, p99 with hedging was at most half of p99 "+
		"without in 1.") {
		t.Fatalf("%v %s", ok, s)
	}
}
