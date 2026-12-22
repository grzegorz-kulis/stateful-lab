//go:build integration

package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/client"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
	"github.com/testcontainers/testcontainers-go"
	tckafka "github.com/testcontainers/testcontainers-go/modules/kafka"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/grzegorz-kulis/stateful-lab/services/kafka-probe/internal/config"
)

// The testcontainers Kafka module drives the Confluent image layout
// (Apache Kafka in KRaft mode); confluent-local 8.3 ships Kafka 4.3.
const kafkaImage = "confluentinc/confluent-local:8.3.3"

// TestProbeEndToEnd runs the real binary wiring against a single-broker
// Kafka: records flow through every partition, a broker outage longer than
// the delivery timeout is counted as produce errors but loses nothing that
// was acknowledged, and the process shuts down cleanly on cancel.
func TestProbeEndToEnd(t *testing.T) {
	ctx := context.Background()
	kafka, err := tckafka.Run(ctx, kafkaImage, tckafka.WithClusterID("kafka-probe-it"))
	testcontainers.CleanupContainer(t, kafka)
	if err != nil {
		t.Fatal(err)
	}
	brokers, err := kafka.Brokers(ctx)
	if err != nil {
		t.Fatal(err)
	}

	const topic, partitions = "kafka-probe", 3
	createTopic(t, brokers, topic, partitions)

	addr := freeAddr(t)
	cfg := config.Config{
		Brokers: brokers, Topic: topic, Group: "kafka-probe-it",
		Interval: 50 * time.Millisecond, ListenAddr: addr,
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- run(runCtx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil))) }()

	before := waitInOrder(t, addr, partitions, nil, 20)
	if code := get("http://" + addr + "/readyz"); code != http.StatusOK {
		t.Errorf("/readyz = %d, want 200", code)
	}

	// Broker outage: frozen longer than the 15s record delivery timeout.
	// `docker pause` keeps the port mapping, unlike a restart.
	docker, err := testcontainers.NewDockerClientWithOpts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer docker.Close()
	id := kafka.GetContainerID()
	if _, err := docker.ContainerPause(ctx, id, client.ContainerPauseOptions{}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Second)
	if _, err := docker.ContainerUnpause(ctx, id, client.ContainerUnpauseOptions{}); err != nil {
		t.Fatal(err)
	}

	after := waitInOrder(t, addr, partitions, before, 20)
	for name, v := range after {
		if (strings.HasPrefix(name, "kafka_probe_lost_total") ||
			strings.HasPrefix(name, "kafka_probe_decode_errors_total") ||
			strings.Contains(name, `verdict="gap"`) ||
			strings.Contains(name, `verdict="misrouted"`)) && v != 0 {
			t.Errorf("%s = %v, want 0", name, v)
		}
	}
	// The outage is visible as stalled acks: franz-go keeps in-flight
	// idempotent batches until the request times out, so records produced
	// during the freeze arrive with end-to-end latency in the seconds.
	const hist = "kafka_probe_end_to_end_latency_seconds"
	if slow := after[hist+"_count"] - after[hist+`_bucket{le="8.192"}`]; slow == 0 {
		t.Errorf("no record saw >8s end-to-end latency during the outage")
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run returned %v on shutdown, want nil", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("run did not stop after cancel")
	}
}

// waitInOrder waits until every partition has at least n more in-order
// records than in base, and returns the latest scrape.
func waitInOrder(t *testing.T, addr string, partitions int, base map[string]float64, n float64) map[string]float64 {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for {
		metrics := scrape(t, addr)
		ok := 0
		for p := range partitions {
			key := fmt.Sprintf(`kafka_probe_consumed_total{partition="%d",verdict="in_order"}`, p)
			if metrics[key]-base[key] >= n {
				ok++
			}
		}
		if ok == partitions {
			return metrics
		}
		if time.Now().After(deadline) {
			t.Fatalf("partitions did not round-trip %v records in time; metrics: %v", n, metrics)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func createTopic(t *testing.T, brokers []string, topic string, partitions int32) {
	t.Helper()
	cl, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	resp, err := kadm.NewClient(cl).CreateTopic(context.Background(), partitions, 1, nil, topic)
	if err != nil || resp.Err != nil {
		t.Fatalf("create topic: %v %v", err, resp.Err)
	}
}

// freeAddr returns a localhost address with a port that was free a moment ago.
func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func get(url string) int {
	resp, err := http.Get(url)
	if err != nil {
		return 0
	}
	resp.Body.Close()
	return resp.StatusCode
}

// scrape returns kafka_probe_* counters keyed by `name{labels}`, plus the
// latency histogram as `name_count` and `name_bucket{le="..."}`.
func scrape(t *testing.T, addr string) map[string]float64 {
	t.Helper()
	out := map[string]float64{}
	resp, err := http.Get("http://" + addr + "/metrics")
	if err != nil {
		return out // server not up yet
	}
	defer resp.Body.Close()
	parser := expfmt.NewTextParser(model.UTF8Validation)
	families, err := parser.TextToMetricFamilies(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	for name, mf := range families {
		if !strings.HasPrefix(name, "kafka_probe_") {
			continue
		}
		if h := mf.GetMetric()[0].GetHistogram(); h != nil {
			out[name+"_count"] = float64(h.GetSampleCount())
			for _, b := range h.GetBucket() {
				out[fmt.Sprintf(`%s_bucket{le="%g"}`, name, b.GetUpperBound())] = float64(b.GetCumulativeCount())
			}
			continue
		}
		for _, m := range mf.GetMetric() {
			var labels []string
			for _, l := range m.GetLabel() {
				labels = append(labels, fmt.Sprintf("%s=%q", l.GetName(), l.GetValue()))
			}
			key := name
			if len(labels) > 0 {
				key += "{" + strings.Join(labels, ",") + "}"
			}
			out[key] = m.GetCounter().GetValue()
		}
	}
	return out
}
