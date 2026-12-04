package sim

import "strconv"

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// Metrics holds int64 counters by name.
type Metrics struct {
	counters map[string]int64
}

// Add increases a counter by n.
func (m *Metrics) Add(name string, n int64) {
	if m.counters == nil {
		m.counters = map[string]int64{}
	}
	m.counters[name] += n
}

// Set overwrites a counter.
func (m *Metrics) Set(name string, n int64) {
	if m.counters == nil {
		m.counters = map[string]int64{}
	}
	m.counters[name] = n
}

// Get returns a counter, zero when unset.
func (m *Metrics) Get(name string) int64 { return m.counters[name] }

// Names lists the counters that were touched, sorted.
func (m *Metrics) Names() []string { return SortedKeys(m.counters) }
