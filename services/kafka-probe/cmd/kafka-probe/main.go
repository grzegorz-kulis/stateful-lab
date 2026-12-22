// Command kafka-probe is a Kafka canary for failure drills: it produces
// sequence-numbered records to every partition of a probe topic, consumes
// them back, and exports loss, duplicates and end-to-end latency as
// Prometheus metrics.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
	"golang.org/x/sync/errgroup"

	"github.com/grzegorz-kulis/stateful-lab/services/kafka-probe/internal/config"
	"github.com/grzegorz-kulis/stateful-lab/services/kafka-probe/internal/consumer"
	"github.com/grzegorz-kulis/stateful-lab/services/kafka-probe/internal/metrics"
	"github.com/grzegorz-kulis/stateful-lab/services/kafka-probe/internal/producer"
)

// version is set at build time (-ldflags "-X main.version=...").
var version = "dev"

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.FromEnv(os.Getenv)
	if err != nil {
		log.Error("invalid configuration", "err", err)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, cfg, log); err != nil {
		log.Error("kafka-probe failed", "err", err)
		os.Exit(1)
	}
}

// run blocks until ctx is cancelled (clean exit, nil) or a component fails.
func run(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	runID := rand.Text()[:12]
	log = log.With("run_id", runID)
	log.Info("starting", "version", version, "brokers", cfg.Brokers, "topic", cfg.Topic, "interval", cfg.Interval)

	common := []kgo.Opt{kgo.SeedBrokers(cfg.Brokers...)}
	if cfg.TLS != nil {
		tlsCfg, err := cfg.TLS.Load()
		if err != nil {
			return fmt.Errorf("tls: %w", err)
		}
		common = append(common, kgo.DialTLSConfig(tlsCfg))
	}

	// Idempotence is on by default in franz-go; together with acks=all a
	// retried record is never duplicated or reordered within a partition.
	producerClient, err := kgo.NewClient(append(common,
		kgo.RecordPartitioner(kgo.ManualPartitioner()),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.RecordDeliveryTimeout(15*time.Second),
	)...)
	if err != nil {
		return fmt.Errorf("producer client: %w", err)
	}
	defer producerClient.Close()

	consumerClient, err := kgo.NewClient(append(common,
		kgo.ConsumerGroup(cfg.Group),
		kgo.ConsumeTopics(cfg.Topic),
	)...)
	if err != nil {
		return fmt.Errorf("consumer client: %w", err)
	}
	defer consumerClient.Close()

	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	m := metrics.New(reg)

	var ready atomic.Bool
	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           routes(reg, &ready),
		ReadHeaderTimeout: 5 * time.Second,
	}

	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("http: %w", err)
		}
		return nil
	})
	g.Go(func() error {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	})
	g.Go(func() error {
		return consumer.New(m, log).Run(ctx, consumerClient)
	})
	g.Go(func() error {
		partitions, err := producer.Partitions(ctx, kadm.NewClient(producerClient), cfg.Topic, 5*time.Second, log)
		if err != nil {
			if ctx.Err() != nil {
				return nil //nolint:nilerr // cancelled while waiting for the topic: clean shutdown
			}
			return err
		}
		log.Info("producing", "partitions", partitions)
		ready.Store(true)
		return producer.New(producerClient, cfg.Topic, runID, partitions, m, log).Run(ctx, cfg.Interval)
	})
	return g.Wait()
}

func routes(reg *prometheus.Registry, ready *atomic.Bool) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{Registry: reg}))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	// Ready once the probe topic is known and producing has started.
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		if !ready.Load() {
			http.Error(w, "waiting for probe topic", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	return mux
}
