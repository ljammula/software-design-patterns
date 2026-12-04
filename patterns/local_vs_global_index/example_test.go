package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

type sent struct {
	from, to string
	msg      any
}

// fakeNet delivers synchronously and records every send.
type fakeNet struct {
	names    []string
	handlers []sim.Handler
	sends    []sent
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) Send(from, to string, msg any) {
	n.sends = append(n.sends, sent{from, to, msg})
	n.handlers[slices.Index(n.names, to)].Receive(from, msg)
}

// targets are the shards that received a request of the kind the test asks for.
func (n *fakeNet) targets(pick func(any) bool) []string {
	var out []string
	for _, s := range n.sends {
		if pick(s.msg) {
			out = append(out, s.to)
		}
	}
	return out
}

// fakeClock runs a timer at once.
type fakeClock struct{}

func (fakeClock) After(_ string, _ int64, fn func()) { fn() }

type fakeMarks struct{ tags []string }

func (m *fakeMarks) Mark(_, tag string) { m.tags = append(m.tags, tag) }

func isQuery(m any) bool { _, ok := m.(queryReq); return ok }
func isAdd(m any) bool   { _, ok := m.(indexAdd); return ok }

// docsOn returns packets whose numbers hash to each of two shards, found by search, so the tests do not
// depend on a chosen hash value.
func packetsOn(shards, want int, species string, count int) []Doc {
	var docs []Doc
	for id := int64(1); len(docs) < count; id++ {
		if ownerOf(packetKey(id), shards) == want {
			docs = append(docs, Doc{ID: id, Species: species})
		}
	}
	return docs
}

func TestLocalLookupAsksEveryShardAndMergesTheReplies(t *testing.T) {
	// Basil packets sit on shard 0 and shard 1, so no single shard can answer.
	docs := append(packetsOn(3, 0, "basil", 2), packetsOn(3, 1, "basil", 1)...)
	slices.SortFunc(docs, func(a, b Doc) int { return int(a.ID - b.ID) })
	n := &fakeNet{}
	out := Run(n, fakeClock{}, &fakeMarks{}, Config{Shards: 3, Preload: docs, Ops: []Op{{Query: "basil"}}})
	if got := n.targets(isQuery); !slices.Equal(got, []string{"shard-1", "shard-2", "shard-3"}) {
		t.Fatalf("lookup went to %v", got)
	}
	if len(out.Answers) != 1 || !slices.Equal(out.Answers[0].Got, out.Answers[0].Want) || len(out.Answers[0].Got) != 3 {
		t.Fatalf("answers %+v", out.Answers)
	}
	if out.QueryMessages != 6 {
		t.Fatalf("lookup messages %d, want 3 requests and 3 replies", out.QueryMessages)
	}
}

func TestGlobalLookupAsksTheSpeciesHomeShardOnly(t *testing.T) {
	docs := append(packetsOn(3, 0, "basil", 2), packetsOn(3, 1, "basil", 1)...)
	n := &fakeNet{}
	out := Run(n, fakeClock{}, &fakeMarks{}, Config{Global: true, Shards: 3, Preload: docs, Ops: []Op{{Query: "basil"}}})
	home := shardName(ownerOf("basil", 3) + 1)
	if got := n.targets(isQuery); !slices.Equal(got, []string{home}) {
		t.Fatalf("lookup went to %v, want only %s", got, home)
	}
	if len(out.Answers[0].Got) != 3 || out.QueryMessages != 2 {
		t.Fatalf("answers %+v, lookup messages %d", out.Answers, out.QueryMessages)
	}
}

func TestGlobalWriteUpdatesTheHomeShardOnlyWhenItIsAnotherShard(t *testing.T) {
	home := ownerOf("dill", 3)
	own := packetsOn(3, home, "dill", 1)[0]
	other := packetsOn(3, (home+1)%3, "dill", 1)[0]
	for _, tc := range []struct {
		name     string
		doc      Doc
		adds     int
		messages int64
	}{
		{"packet stored on the home shard", own, 0, 2},
		{"packet stored elsewhere", other, 1, 4},
	} {
		n := &fakeNet{}
		out := Run(n, fakeClock{}, &fakeMarks{}, Config{Global: true, Shards: 3, Ops: []Op{{Write: true, Doc: tc.doc}, {Query: "dill"}}})
		if got := len(n.targets(isAdd)); got != tc.adds || out.WriteMessages != tc.messages {
			t.Errorf("%s: %d index updates, %d write messages", tc.name, got, out.WriteMessages)
		}
		if len(out.Answers) != 1 || !slices.Equal(out.Answers[0].Got, []int64{tc.doc.ID}) {
			t.Errorf("%s: lookup after the write found %+v", tc.name, out.Answers)
		}
	}
}

func TestLocalWriteIsOneRequestAndOneAcknowledgement(t *testing.T) {
	n := &fakeNet{}
	out := Run(n, fakeClock{}, &fakeMarks{}, Config{Shards: 4, Ops: []Op{{Write: true, Doc: Doc{ID: 5, Species: "kale"}}}})
	if out.WriteMessages != 2 || out.OpsDone != 1 {
		t.Fatalf("write messages %d, ops done %d", out.WriteMessages, out.OpsDone)
	}
}

func TestEachStageIsMarkedOnce(t *testing.T) {
	marks := &fakeMarks{}
	Run(&fakeNet{}, fakeClock{}, marks, exampleConfig(true))
	want := []string{"query", "answered", "write", "stored"}
	if !slices.Equal(marks.tags, want) {
		t.Fatalf("marks %v, want %v", marks.tags, want)
	}
}

func TestSimulatedWorldBothArmsAnswerAndTheirCostsDiffer(t *testing.T) {
	local, _ := Scenario(exampleSeed, exampleConfig(false), 0)
	global, _ := Scenario(exampleSeed, exampleConfig(true), 0)
	n := len(exampleOps())
	if !Correct(*local, n) || !Correct(*global, n) {
		t.Fatalf("local %+v, global %+v", *local, *global)
	}
	if local.QueryMessages != 4*2*exampleShards {
		t.Fatalf("local lookup messages %d, want 4 lookups to %d shards each way", local.QueryMessages, exampleShards)
	}
	if global.QueryMessages != 4*2 {
		t.Fatalf("global lookup messages %d, want 4 lookups to one shard each way", global.QueryMessages)
	}
	if local.WriteMessages != 3*2 || global.WriteMessages < local.WriteMessages {
		t.Fatalf("write messages: local %d, global %d", local.WriteMessages, global.WriteMessages)
	}
}
