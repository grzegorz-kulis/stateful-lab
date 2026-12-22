// Package producer writes one sequence-numbered probe record to every
// partition of the probe topic per interval.
package producer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/grzegorz-kulis/stateful-lab/services/kafka-probe/internal/message"
	"github.com/grzegorz-kulis/stateful-lab/services/kafka-probe/internal/metrics"
)

// Client is the part of *kgo.Client the producer uses. The client must be
// configured with kgo.ManualPartitioner and acks=all.
type Client interface {
	ProduceSync(ctx context.Context, rs ...*kgo.Record) kgo.ProduceResults
}

// Producer keeps the next sequence number per partition. A sequence number
// is only advanced once the brokers acknowledged it, so every gap the
// consumer sees is an acknowledged record that was lost.
type Producer struct {
	client  Client
	topic   string
	runID   string
	next    map[int32]uint64
	metrics *metrics.Metrics
	log     *slog.Logger
	now     func() time.Time
}

// New returns a Producer for the given partitions of topic.
func New(client Client, topic, runID string, partitions []int32, m *metrics.Metrics, log *slog.Logger) *Producer {
	next := make(map[int32]uint64, len(partitions))
	for _, p := range partitions {
		next[p] = 0
	}
	return &Producer{client: client, topic: topic, runID: runID, next: next, metrics: m, log: log, now: time.Now}
}

// Run produces every interval until ctx is cancelled.
func (p *Producer) Run(ctx context.Context, interval time.Duration) error {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			p.Tick(ctx)
		}
	}
}

// Tick produces one record per partition and waits for all acks. Partitions
// are produced together so one unavailable leader does not delay the others'
// requests.
func (p *Producer) Tick(ctx context.Context) {
	sentAt := p.now()
	records := make([]*kgo.Record, 0, len(p.next))
	for partition, seq := range p.next {
		m := message.Message{RunID: p.runID, Partition: partition, Seq: seq, SentAt: sentAt}
		records = append(records, &kgo.Record{Topic: p.topic, Partition: partition, Value: m.Encode()})
	}
	for _, r := range p.client.ProduceSync(ctx, records...) {
		partition := strconv.Itoa(int(r.Record.Partition))
		if r.Err != nil {
			if ctx.Err() != nil {
				return // shutting down, not a broker failure
			}
			p.metrics.ProduceErrors.WithLabelValues(partition).Inc()
			p.log.Warn("produce failed", "partition", r.Record.Partition, "seq", p.next[r.Record.Partition], "err", r.Err)
			continue
		}
		p.next[r.Record.Partition]++
		p.metrics.Produced.WithLabelValues(partition).Inc()
	}
}

// Admin is the part of *kadm.Client used to discover partitions.
type Admin interface {
	ListTopics(ctx context.Context, topics ...string) (kadm.TopicDetails, error)
}

// Partitions waits until topic exists and returns its partition numbers. The
// topic is owned by the Kafka cluster's GitOps config, so the probe waits for
// it instead of creating it.
func Partitions(ctx context.Context, adm Admin, topic string, retry time.Duration, log *slog.Logger) ([]int32, error) {
	for {
		partitions, err := partitions(ctx, adm, topic)
		if err == nil {
			return partitions, nil
		}
		log.Warn("probe topic not available yet", "topic", topic, "err", err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(retry):
		}
	}
}

func partitions(ctx context.Context, adm Admin, topic string) ([]int32, error) {
	topics, err := adm.ListTopics(ctx, topic)
	if err != nil {
		return nil, err
	}
	td, ok := topics[topic]
	if !ok {
		return nil, errors.New("topic not in metadata response")
	}
	if td.Err != nil {
		return nil, td.Err
	}
	if len(td.Partitions) == 0 {
		return nil, fmt.Errorf("topic %s has no partitions", topic)
	}
	return td.Partitions.Numbers(), nil
}
