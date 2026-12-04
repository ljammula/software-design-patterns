package main

import "github.com/ljammula/software-design-patterns/sim"

// exampleConfig is the example's run: three monitors upgraded one by one, 20 ms apart, over four rounds.
func exampleConfig(tolerant bool) Config {
	return Config{Tolerant: tolerant, Monitors: 3, Rounds: 4, UpgradeAt: []int64{62, 87, 42}}
}

// Scenario runs one config in a simulated world.
func Scenario(seed uint64, cfg Config) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{})
	out := Run(w, w, w.Log, cfg)
	w.Run(1000)
	return out, w
}
