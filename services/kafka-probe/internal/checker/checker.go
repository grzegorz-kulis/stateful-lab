// Package checker decides, record by record, whether the probe's stream is
// intact.
//
// The producer only advances a partition's sequence after the broker acked
// it, so within one run and partition the consumer must see 0, 1, 2, ...
// Kafka preserves order within a partition and the producer is idempotent,
// so anything else has one of two causes:
//   - a jump forward: acknowledged records were lost (Gap);
//   - a step back or repeat: records were delivered again, e.g. after a
//     consumer rebalance before offsets were committed (Duplicate).
package checker

import "github.com/grzegorz-kulis/stateful-lab/services/kafka-probe/internal/message"

// Verdict classifies one observed record.
type Verdict int

const (
	// First is the first record seen for a run and partition; it seeds the
	// expected sequence (the consumer may start mid-stream).
	First Verdict = iota
	// InOrder is exactly the next expected sequence number.
	InOrder
	// Gap means Missing acknowledged records never arrived.
	Gap
	// Duplicate is a record at or below the last seen sequence.
	Duplicate
	// Misrouted is a record read from a different partition than it was
	// produced to.
	Misrouted
)

func (v Verdict) String() string {
	return [...]string{"first", "in_order", "gap", "duplicate", "misrouted"}[v]
}

// Observation is the outcome of checking one record.
type Observation struct {
	Verdict Verdict
	// Missing is the number of lost records; set only for Gap.
	Missing uint64
}

type stream struct {
	runID     string
	partition int32
}

// Checker tracks the last sequence seen per run and partition. It is not
// safe for concurrent use; the consumer calls it from one goroutine.
type Checker struct {
	last map[stream]uint64
}

// New returns an empty Checker.
func New() *Checker {
	return &Checker{last: make(map[stream]uint64)}
}

// Observe checks m, which was read from partition.
func (c *Checker) Observe(m message.Message, partition int32) Observation {
	if m.Partition != partition {
		return Observation{Verdict: Misrouted}
	}
	key := stream{m.RunID, m.Partition}
	last, seen := c.last[key]
	switch {
	case !seen:
		c.last[key] = m.Seq
		return Observation{Verdict: First}
	case m.Seq == last+1:
		c.last[key] = m.Seq
		return Observation{Verdict: InOrder}
	case m.Seq > last+1:
		c.last[key] = m.Seq
		return Observation{Verdict: Gap, Missing: m.Seq - last - 1}
	default:
		return Observation{Verdict: Duplicate}
	}
}
