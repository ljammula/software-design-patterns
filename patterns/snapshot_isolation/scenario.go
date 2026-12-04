package main

import "github.com/ljammula/software-design-patterns/sim"

const runUntilMs = 400

// examplePlan is one count at 10 ms and one move of 20 tins from north to south at 15 ms.
func examplePlan() Plan {
	return Plan{CountAt: []int64{10}, Moves: []Move{{At: 15, From: northShop, To: southShop, N: 20}}}
}

// scenarioFaults make the interleaving the same on every seed: the database's replies to the auditor
// take 25 ms, and the move reaches the database 5 ms after it is sent, so it commits after the first
// read has been served and before the second arrives.
func scenarioFaults() []sim.Fault {
	return []sim.Fault{
		sim.Delay(dbNode, auditorNode, 0, runUntilMs, 25, 25),
		sim.Delay(moverNode, dbNode, 0, runUntilMs, 5, 5),
	}
}

// Scenario runs one configuration in a simulated world with those faults.
func Scenario(seed uint64, cfg Config) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{Faults: scenarioFaults()})
	out := Run(w, w, w.Log, cfg, examplePlan())
	w.Run(runUntilMs)
	return out, w
}
