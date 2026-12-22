// Package consumer reads the probe topic back and feeds every record through
// the checker.
package consumer

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/grzegorz-kulis/stateful-lab/services/kafka-probe/internal/checker"
	"github.com/grzegorz-kulis/stateful-lab/services/kafka-probe/internal/message"
	"github.com/grzegorz-kulis/stateful-lab/services/kafka-probe/internal/metrics"
)

// Consumer turns probe records into metrics.
type Consumer struct {
	checker *checker.Checker
	metrics *metrics.Metrics
	log     *slog.Logger
	now     func() time.Time
}

// New returns a Consumer with an empty checker.
func New(m *metrics.Metrics, log *slog.Logger) *Consumer {
	return &Consumer{checker: checker.New(), metrics: m, log: log, now: time.Now}
}

// Run polls client (a consumer-group client subscribed to the probe topic)
// until ctx is cancelled. Offsets are auto-committed by the client.
func (c *Consumer) Run(ctx context.Context, client *kgo.Client) error {
	for {
		fetches := client.PollFetches(ctx)
		if ctx.Err() != nil {
			return nil //nolint:nilerr // cancellation is the normal way to stop
		}
		fetches.EachError(func(topic string, partition int32, err error) {
			c.log.Warn("fetch failed", "topic", topic, "partition", partition, "err", err)
		})
		fetches.EachRecord(c.Handle)
	}
}

// Handle checks one record.
func (c *Consumer) Handle(r *kgo.Record) {
	m, err := message.Decode(r.Value)
	if err != nil {
		c.metrics.DecodeErrors.Inc()
		c.log.Warn("skipping foreign record", "partition", r.Partition, "offset", r.Offset, "err", err)
		return
	}
	obs := c.checker.Observe(m, r.Partition)
	partition := strconv.Itoa(int(r.Partition))
	c.metrics.Consumed.WithLabelValues(partition, obs.Verdict.String()).Inc()

	switch obs.Verdict {
	case checker.Gap:
		c.metrics.Lost.WithLabelValues(partition).Add(float64(obs.Missing))
		c.log.Error("acknowledged records lost",
			"partition", r.Partition, "run_id", m.RunID, "missing", obs.Missing, "resumed_at_seq", m.Seq)
		c.metrics.Latency.Observe(c.now().Sub(m.SentAt).Seconds())
	case checker.First, checker.InOrder:
		c.metrics.Latency.Observe(c.now().Sub(m.SentAt).Seconds())
	case checker.Duplicate, checker.Misrouted:
		// Redeliveries and misroutes say nothing about current latency.
	}
}
