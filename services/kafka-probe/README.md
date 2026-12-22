# kafka-probe

A Kafka canary for failure drills. Every interval it produces one record to
**every partition** of the probe topic (`acks=all`, idempotent) and consumes
them back in a consumer group. Each record carries `{run_id, partition, seq,
sent_at}`; a partition's `seq` only advances once the brokers acknowledged it.
So on the consumer side:

| Seen | Meaning | Metric |
|---|---|---|
| `seq = last + 1` | healthy | `kafka_probe_consumed_total{verdict="in_order"}` |
| `seq > last + 1` | **acknowledged records lost** | `kafka_probe_lost_total` (+ `verdict="gap"`) |
| `seq <= last` | redelivery (e.g. rebalance before commit) | `verdict="duplicate"` |
| other partition | misrouted | `verdict="misrouted"` |

Plus `kafka_probe_produced_total`, `kafka_probe_produce_errors_total` and
`kafka_probe_end_to_end_latency_seconds`. A write outage shows as
`rate(kafka_probe_produced_total)` dropping to 0 and a latency spike: franz-go
holds in-flight idempotent batches until the request times out instead of
failing them early.

The probe never creates its topic; it waits for it (`/readyz` is 503 until
then). The topic belongs to the Kafka cluster's config (`replicas: 3`,
`min.insync.replicas: 2`).

## Configuration

| Variable | Default | |
|---|---|---|
| `PROBE_BROKERS` | (required) | comma-separated `host:port` |
| `PROBE_TOPIC` | `kafka-probe` | |
| `PROBE_GROUP` | `kafka-probe` | consumer group |
| `PROBE_INTERVAL` | `1s` | per-partition produce interval (min 10ms) |
| `PROBE_LISTEN_ADDR` | `:8080` | `/metrics`, `/healthz`, `/readyz` |
| `PROBE_TLS_CA_FILE` | | enables TLS; cluster CA (`ca.crt`) |
| `PROBE_TLS_CERT_FILE`, `PROBE_TLS_KEY_FILE` | | mTLS client cert, e.g. a Strimzi KafkaUser secret |

## Development

```bash
make test               # from the repo root: unit tests
make test-integration   # end-to-end against Kafka in Docker, including a broker freeze
```

Release: `git tag kafka-probe/v0.1.0 && git push origin kafka-probe/v0.1.0`.
