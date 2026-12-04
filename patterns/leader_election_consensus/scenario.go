package main

import "github.com/ljammula/software-design-patterns/sim"

const (
	exampleSplitAtMs  = 500
	exampleHealAtMs   = 1300
	exampleWriteAtMs  = 800
	exampleStaggerMs  = 40
	exampleFirstMs    = 150
	exampleClientAMin = true // client-a is on the side of two
)

// examplePlan has both clients send their value at 800 ms.
func examplePlan() Plan { return Plan{WriteAt: []int64{exampleWriteAtMs, exampleWriteAtMs}} }

// exampleDraw gives node n1 the shortest timeout and each later node 40 ms more, so n1 wins the first
// election and, once the network splits, n3 times out first on its side.
func exampleDraw(stream string, _, _ int64) int64 {
	for i, name := range nodeNames {
		if name == stream {
			return exampleFirstMs + int64(i)*exampleStaggerMs
		}
	}
	return electionHiMs
}

// SplitFaults cut every link between the two groups of nodes during [from, to), and cut each client off
// from the group it is not on.
func SplitFaults(minority []string, clientAWithMinority, clientBWithMinority bool, from, to int64) []sim.Fault {
	var majority []string
	for _, n := range nodeNames {
		if !contains(minority, n) {
			majority = append(majority, n)
		}
	}
	var fs []sim.Fault
	for _, a := range minority {
		for _, b := range majority {
			fs = append(fs, sim.Partition(a, b, from, to))
		}
	}
	for i, withMinority := range []bool{clientAWithMinority, clientBWithMinority} {
		far := majority
		if !withMinority {
			far = minority
		}
		for _, n := range far {
			fs = append(fs, sim.Partition(clientNames[i], n, from, to))
		}
	}
	return fs
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// scenarioFaults split {n1, n2} from {n3, n4, n5} from 500 to 1300 ms, with client-a on the side of two
// and client-b on the side of three.
func scenarioFaults() []sim.Fault {
	return SplitFaults([]string{"n1", "n2"}, exampleClientAMin, !exampleClientAMin, exampleSplitAtMs, exampleHealAtMs)
}

// Scenario runs one design in a simulated world with those faults and fixed election timeouts.
func Scenario(seed uint64, cfg Config) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{Faults: scenarioFaults()})
	out := Run(env{net: w, clock: w, mark: w.Log, rec: w.Log, draw: exampleDraw}, cfg, examplePlan())
	w.Run(runUntilMs)
	out.Finish(w.Now())
	return out, w
}
