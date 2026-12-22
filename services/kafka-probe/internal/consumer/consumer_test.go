package consumer

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/grzegorz-kulis/stateful-lab/services/kafka-probe/internal/message"
	"github.com/grzegorz-kulis/stateful-lab/services/kafka-probe/internal/metrics"
)

func TestHandle(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := metrics.New(reg)
	c := New(m, slog.New(slog.NewTextHandler(io.Discard, nil)))
	sent := time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return sent.Add(20 * time.Millisecond) }

	rec := func(seq uint64) *kgo.Record {
		return &kgo.Record{Partition: 0, Value: message.Message{RunID: "r", Partition: 0, Seq: seq, SentAt: sent}.Encode()}
	}
	for _, r := range []*kgo.Record{rec(0), rec(1), rec(5), rec(5), {Partition: 0, Value: []byte("junk")}} {
		c.Handle(r)
	}

	checks := map[string]struct{ got, want float64 }{
		"first":     {testutil.ToFloat64(m.Consumed.WithLabelValues("0", "first")), 1},
		"in_order":  {testutil.ToFloat64(m.Consumed.WithLabelValues("0", "in_order")), 1},
		"gap":       {testutil.ToFloat64(m.Consumed.WithLabelValues("0", "gap")), 1},
		"duplicate": {testutil.ToFloat64(m.Consumed.WithLabelValues("0", "duplicate")), 1},
		"lost":      {testutil.ToFloat64(m.Lost.WithLabelValues("0")), 3},
		"decode":    {testutil.ToFloat64(m.DecodeErrors), 1},
	}
	for name, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", name, c.got, c.want)
		}
	}
	// first, in_order and gap are timed; the duplicate is not.
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	var samples uint64
	for _, mf := range mfs {
		if mf.GetName() == "kafka_probe_end_to_end_latency_seconds" {
			samples = mf.GetMetric()[0].GetHistogram().GetSampleCount()
		}
	}
	if samples != 3 {
		t.Errorf("latency samples = %d, want 3", samples)
	}
}
