package main

import (
	"strings"
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestComparisonIsAValidSpec(t *testing.T) {
	if err := compare.Validate(pattern{}.Comparison()); err != nil {
		t.Fatal(err)
	}
}

// armOf is one case's arm: bytes moved, mean read ms, ms until the added machines are ready.
func armOf(bytes, mean, ready int64) compare.Arm {
	return compare.Arm{Correct: true, Acked: 1, Attempted: 1, Values: []int64{bytes, mean, ready}}
}

// pair is the arms of two cases that satisfy the claim.
func pair() (without, with []compare.Arm) {
	return []compare.Arm{armOf(900, 14, 160), armOf(2400, 14, 310)}, []compare.Arm{armOf(0, 29, 10), armOf(0, 40, 10)}
}

func two() []compare.Case { return make([]compare.Case, 2) }

func TestClaimAcceptsNoBytesFastReadyAndABoundedReadPrice(t *testing.T) {
	without, with := pair()
	if ok, s := claim(two())(without, with); !ok || !strings.Contains(s, "in 2 of 2 cases") {
		t.Fatalf("%v %s", ok, s)
	}
}

func TestClaimRejectsEachWayTheBoundCanFail(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(without, with []compare.Arm)
	}{
		{"shared storage moved bytes", func(_, w []compare.Arm) { w[1] = armOf(100, 40, 10) }},
		{"own disks moved nothing", func(wo, _ []compare.Arm) { wo[0] = armOf(0, 14, 160) }},
		{"added machines ready too late", func(_, w []compare.Arm) { w[0] = armOf(0, 29, 21) }},
		{"own disks were ready sooner", func(wo, _ []compare.Arm) { wo[0] = armOf(900, 14, 10) }},
		{"read price over the bound", func(_, w []compare.Arm) { w[1] = armOf(0, 14+readPriceBoundMs+1, 10) }},
	}
	for _, c := range cases {
		without, with := pair()
		c.mutate(without, with)
		if ok, _ := claim(two())(without, with); ok {
			t.Errorf("%s: claim accepted", c.name)
		}
	}
	without, with := pair()
	with[1] = armOf(0, 14+readPriceBoundMs, 10)
	if ok, _ := claim(two())(without, with); !ok {
		t.Error("a read price exactly at the bound was rejected")
	}
}

func TestClaimNeedsEveryCase(t *testing.T) {
	without, with := pair()
	if ok, _ := claim(make([]compare.Case, 3))(without, with); ok {
		t.Fatal("a claim over fewer arms than cases was accepted")
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 36 || cs[0].ID != "a01-s000-1" || cs[35].ID != "a12-s500-4" || cs[0].Seed != firstSeed || cs[35].Seed != firstSeed+35 {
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

func TestSharedStoragePaysOnEveryReadAndSavesOnScaling(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Claim == nil || !r.Claim.OK {
		t.Fatalf("claim: %+v", r.Claim)
	}
	if r.Arms.With.All.Correct != r.Arms.With.All.Cases || r.Arms.Without.All.Correct != r.Arms.Without.All.Cases {
		t.Error("an arm left a read unanswered")
	}
	for _, p := range r.Params {
		for _, row := range p.Rows {
			switch p.Name {
			case paramScan:
				if !row.Loses {
					t.Errorf("scan share %d: shared storage did not lose on the mean read", row.Value)
				}
			case paramAdded:
				if row.Loses {
					t.Errorf("%d machines added: shared storage lost on bytes moved", row.Value)
				}
			}
		}
	}
}

func TestMoreScansWidenTheReadPrice(t *testing.T) {
	gap := func(scan int64) int64 {
		c := compare.Case{ID: "x", Seed: 5, Params: []compare.Param{{Name: paramAdded, Value: 4}, {Name: paramScan, Value: scan}}}
		return armFor(c, true, 0).Values[1] - armFor(c, false, 0).Values[1]
	}
	if gap(0) >= gap(500) {
		t.Fatalf("read price %d with no scans, %d with half scans", gap(0), gap(500))
	}
}
