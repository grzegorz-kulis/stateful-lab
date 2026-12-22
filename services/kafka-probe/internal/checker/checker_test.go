package checker

import (
	"testing"

	"github.com/grzegorz-kulis/stateful-lab/services/kafka-probe/internal/message"
)

type record struct {
	run       string
	partition int32 // read from
	produced  int32 // produced to
	seq       uint64
}

func TestObserve(t *testing.T) {
	tests := []struct {
		name    string
		records []record
		want    []Observation
	}{
		{
			name:    "contiguous stream",
			records: []record{{"a", 0, 0, 5}, {"a", 0, 0, 6}, {"a", 0, 0, 7}},
			want:    []Observation{{Verdict: First}, {Verdict: InOrder}, {Verdict: InOrder}},
		},
		{
			name:    "gap counts missing records",
			records: []record{{"a", 0, 0, 1}, {"a", 0, 0, 2}, {"a", 0, 0, 6}, {"a", 0, 0, 7}},
			want:    []Observation{{Verdict: First}, {Verdict: InOrder}, {Verdict: Gap, Missing: 3}, {Verdict: InOrder}},
		},
		{
			name:    "redelivery after rebalance is a duplicate, then the stream continues",
			records: []record{{"a", 0, 0, 1}, {"a", 0, 0, 2}, {"a", 0, 0, 3}, {"a", 0, 0, 2}, {"a", 0, 0, 3}, {"a", 0, 0, 4}},
			want: []Observation{
				{Verdict: First}, {Verdict: InOrder}, {Verdict: InOrder},
				{Verdict: Duplicate}, {Verdict: Duplicate}, {Verdict: InOrder},
			},
		},
		{
			name:    "partitions are independent",
			records: []record{{"a", 0, 0, 1}, {"a", 1, 1, 10}, {"a", 0, 0, 2}, {"a", 1, 1, 11}},
			want:    []Observation{{Verdict: First}, {Verdict: First}, {Verdict: InOrder}, {Verdict: InOrder}},
		},
		{
			name:    "producer restart starts a new run, no false gap",
			records: []record{{"a", 0, 0, 1}, {"a", 0, 0, 2}, {"b", 0, 0, 0}, {"b", 0, 0, 1}},
			want:    []Observation{{Verdict: First}, {Verdict: InOrder}, {Verdict: First}, {Verdict: InOrder}},
		},
		{
			name:    "misrouted record does not disturb the stream",
			records: []record{{"a", 0, 0, 1}, {"a", 1, 0, 2}, {"a", 0, 0, 2}},
			want:    []Observation{{Verdict: First}, {Verdict: Misrouted}, {Verdict: InOrder}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := New()
			for i, r := range tt.records {
				got := c.Observe(message.Message{RunID: r.run, Partition: r.produced, Seq: r.seq}, r.partition)
				if got != tt.want[i] {
					t.Errorf("record %d %+v: got %+v (%s), want %+v (%s)", i, r, got, got.Verdict, tt.want[i], tt.want[i].Verdict)
				}
			}
		})
	}
}
