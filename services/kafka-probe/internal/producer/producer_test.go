package producer

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/grzegorz-kulis/stateful-lab/services/kafka-probe/internal/message"
	"github.com/grzegorz-kulis/stateful-lab/services/kafka-probe/internal/metrics"
)

// fakeClient acks every record except those for partitions in fail.
type fakeClient struct {
	fail map[int32]bool
	sent []message.Message
}

func (f *fakeClient) ProduceSync(_ context.Context, rs ...*kgo.Record) kgo.ProduceResults {
	var out kgo.ProduceResults
	for _, r := range rs {
		res := kgo.ProduceResult{Record: r}
		if f.fail[r.Partition] {
			res.Err = errors.New("NOT_ENOUGH_REPLICAS")
		} else {
			m, err := message.Decode(r.Value)
			if err != nil {
				panic(err)
			}
			f.sent = append(f.sent, m)
		}
		out = append(out, res)
	}
	return out
}

func newProducer(c Client, partitions ...int32) (*Producer, *metrics.Metrics) {
	m := metrics.New(prometheus.NewRegistry())
	return New(c, "probe", "run-1", partitions, m, slog.New(slog.NewTextHandler(io.Discard, nil))), m
}

func seqs(sent []message.Message, partition int32) []uint64 {
	var out []uint64
	for _, m := range sent {
		if m.Partition == partition {
			out = append(out, m.Seq)
		}
	}
	return out
}

func TestTickAdvancesOnlyAckedPartitions(t *testing.T) {
	c := &fakeClient{fail: map[int32]bool{}}
	p, m := newProducer(c, 0, 1)

	p.Tick(context.Background()) // 0:0 1:0
	c.fail[1] = true             // partition 1 loses its ISR quorum
	p.Tick(context.Background()) // 0:1 1:retry(1) fails
	p.Tick(context.Background()) // 0:2 1:retry(1) fails
	c.fail[1] = false            // recovered
	p.Tick(context.Background()) // 0:3 1:1

	if got, want := seqs(c.sent, 0), []uint64{0, 1, 2, 3}; !equal(got, want) {
		t.Errorf("partition 0 seqs = %v, want %v", got, want)
	}
	// No sequence number is skipped on partition 1: the consumer must not
	// see a gap for records that were never acknowledged.
	if got, want := seqs(c.sent, 1), []uint64{0, 1}; !equal(got, want) {
		t.Errorf("partition 1 seqs = %v, want %v", got, want)
	}
	if got := testutil.ToFloat64(m.ProduceErrors.WithLabelValues("1")); got != 2 {
		t.Errorf("produce errors on partition 1 = %v, want 2", got)
	}
	if got := testutil.ToFloat64(m.Produced.WithLabelValues("0")); got != 4 {
		t.Errorf("produced on partition 0 = %v, want 4", got)
	}
}

func TestTickDoesNotCountErrorsDuringShutdown(t *testing.T) {
	c := &fakeClient{fail: map[int32]bool{0: true}}
	p, m := newProducer(c, 0)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p.Tick(ctx)
	if got := testutil.ToFloat64(m.ProduceErrors.WithLabelValues("0")); got != 0 {
		t.Errorf("produce errors = %v, want 0", got)
	}
}

type fakeAdmin struct {
	calls   int
	readyAt int
}

func (f *fakeAdmin) ListTopics(_ context.Context, topics ...string) (kadm.TopicDetails, error) {
	f.calls++
	if f.calls < f.readyAt {
		return kadm.TopicDetails{topics[0]: {Topic: topics[0], Err: kerr.UnknownTopicOrPartition}}, nil
	}
	return kadm.TopicDetails{topics[0]: {Topic: topics[0], Partitions: kadm.PartitionDetails{
		0: {Partition: 0}, 2: {Partition: 2}, 1: {Partition: 1},
	}}}, nil
}

func TestPartitionsWaitsForTopic(t *testing.T) {
	adm := &fakeAdmin{readyAt: 3}
	got, err := Partitions(context.Background(), adm, "probe", time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if want := []int32{0, 1, 2}; !equal(got, want) || adm.calls != 3 {
		t.Fatalf("got %v after %d calls, want %v after 3", got, adm.calls, want)
	}
}

func TestPartitionsStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Partitions(ctx, &fakeAdmin{readyAt: 1 << 30}, "probe", time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil))); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
}

func equal[T comparable](a, b []T) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
