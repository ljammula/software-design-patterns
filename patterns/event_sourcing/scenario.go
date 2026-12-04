package main

import "github.com/ljammula/software-design-patterns/sim"

// exampleMoves are the eight moves of the example; the first and the fourth are draws of 100 litres or more.
var exampleMoves = []int64{-150, 120, 200, -180, 90, -120, 160, -60}

// exampleConfig is the example's run: the drop-big-draws bug, fixed after five moves.
func exampleConfig(keep bool) Config {
	return Config{Keep: keep, Bug: BugSkipsDraw, Moves: exampleMoves, DeployAt: 5*moveEveryMs + 10}
}

// Scenario runs one config in a simulated world.
func Scenario(seed uint64, cfg Config) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{})
	out := Run(w, w, w.Log, cfg)
	w.Run(1000)
	return out, w
}
