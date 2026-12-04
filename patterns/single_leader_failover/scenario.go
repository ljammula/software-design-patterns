package main

import "github.com/ljammula/software-design-patterns/sim"

// exampleWrites are the times the client sends jobs 1 to 3 in the example.
var exampleWrites = []int64{10, 30, 50}

const exampleCrashMs = 100

// scenarioFaults crash the main desk at 100 ms. Its copies to east arrive 250 to 260 ms after they are
// sent, and west's answers to the manager take 40 ms.
func scenarioFaults() []sim.Fault {
	return []sim.Fault{
		sim.Crash(mainDesk, exampleCrashMs, runUntilMs+1),
		sim.Delay(mainDesk, eastDesk, 0, runUntilMs, 250, 260),
		sim.Delay(westDesk, managerNode, 0, runUntilMs, 40, 40),
	}
}

// Scenario runs one configuration in a simulated world with those faults.
func Scenario(seed uint64, cfg Config) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{Faults: scenarioFaults()})
	out := Run(w, w, w.Log, cfg, exampleWrites)
	w.Run(runUntilMs)
	return out, w
}
