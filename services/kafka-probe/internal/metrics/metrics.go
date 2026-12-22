// Package metrics defines the probe's Prometheus metrics. During a drill
// these are the evidence: rate(produced) going to zero is the write outage,
// lost > 0 is data loss, and the latency histogram shows the recovery.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Metrics is the probe's metric set.
type Metrics struct {
	Produced      *prometheus.CounterVec
	ProduceErrors *prometheus.CounterVec
	Consumed      *prometheus.CounterVec
	Lost          *prometheus.CounterVec
	DecodeErrors  prometheus.Counter
	Latency       prometheus.Histogram
}

// New registers the metrics on reg.
func New(reg prometheus.Registerer) *Metrics {
	f := promauto.With(reg)
	return &Metrics{
		Produced: f.NewCounterVec(prometheus.CounterOpts{
			Name: "kafka_probe_produced_total",
			Help: "Probe records acknowledged by the brokers (acks=all).",
		}, []string{"partition"}),
		ProduceErrors: f.NewCounterVec(prometheus.CounterOpts{
			Name: "kafka_probe_produce_errors_total",
			Help: "Probe records that failed to be acknowledged; they are retried with the same sequence number.",
		}, []string{"partition"}),
		Consumed: f.NewCounterVec(prometheus.CounterOpts{
			Name: "kafka_probe_consumed_total",
			Help: "Probe records consumed, by checker verdict (first, in_order, gap, duplicate, misrouted).",
		}, []string{"partition", "verdict"}),
		Lost: f.NewCounterVec(prometheus.CounterOpts{
			Name: "kafka_probe_lost_total",
			Help: "Acknowledged probe records that were never consumed (sequence gaps).",
		}, []string{"partition"}),
		DecodeErrors: f.NewCounter(prometheus.CounterOpts{
			Name: "kafka_probe_decode_errors_total",
			Help: "Records on the probe topic that are not probe messages.",
		}),
		Latency: f.NewHistogram(prometheus.HistogramOpts{
			Name:    "kafka_probe_end_to_end_latency_seconds",
			Help:    "Time from producing a probe record to consuming it.",
			Buckets: prometheus.ExponentialBuckets(0.001, 2, 16), // 1ms .. ~33s
		}),
	}
}
