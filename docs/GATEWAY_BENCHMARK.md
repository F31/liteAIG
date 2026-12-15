# Gateway Benchmark

`cmd/loadbench` drives a real LiteAIG Gateway with OpenAI-compatible chat requests and reports throughput, latency percentiles, streaming TTFT, error rate, and SLO violations.

## Command

```sh
go run ./cmd/loadbench \
  --gateway http://127.0.0.1:18082 \
  --key sk-lia-v1_... \
  --model default-chat \
  --duration 10s \
  --concurrency 8 \
  --rps-floor 50 \
  --p99-ms-floor 500 \
  --max-error-rate 0.02 \
  --json \
  --report bench-chat.json
```

Add `--stream` to measure SSE streaming and `ttftP99Ms`.

For benchmark-only local runs, raise the gateway limiter above the target load, for example `--gateway-rpm=60000`. The Lite default is 600 RPM/burst and will intentionally produce `429 Too Many Requests` once exhausted.

## Local Reference

SQLite LiteAIG + loopback mock OpenAI provider, 5s duration, concurrency 8, limiter raised to 60000 RPM (burst equals RPM):

| Mode | RPS | P99 | TTFT P99 | Error Rate |
|---|---:|---:|---:|---:|
| chat | 746.3 | 62.2 ms | n/a | 0% |
| stream | 1720.6 | 8.1 ms | 8.1 ms | 0% |

Treat these as a local smoke baseline, not a Standard/Enterprise capacity claim. Capture topology, provider behavior, limiter settings, duration, concurrency, and report artifact with every release benchmark.

Machine-readable reference artifacts live under `benchmarks/`: `baseline-chat.json` and `baseline-stream.json` for the SQLite Lite mock-provider run, and `baseline-standard-chat.json` / `baseline-standard-stream.json` for a Standard-profile single instance with isolated PostgreSQL + Redis coordination (10s, concurrency 8, 4096-byte prompts). Always compare candidates against a baseline captured on the same topology and host class.

## Standard-Tier Reference (real topology)

Standard topology: two `mode=all` replicas sharing **Postgres + Redis coordination** (`--coordinator=redis://...`), `--gateway-rpm=60000`, loopback mock provider, 20s windows, concurrency 8 per replica. Load split by hitting each replica's gateway directly. Measured on `beececd5` (Linux/amd64, containerized Postgres 17 / Redis 7 on localhost):

| Mode | Topology | RPS (per replica) | Combined RPS | P99 | TTFT P99 | Error Rate |
|---|---|---:|---:|---:|---:|---:|
| chat | single replica | 669 / 631 | — | 16.5 ms | n/a | 0% |
| chat | two replicas (split) | 609 / 612 | **1221** | 25.2 ms | n/a | 0% |
| stream | single replica | 482 | — | 22.2 ms | 22.0 ms | 0% |
| stream | two replicas (split) | 501 / 648 | **1149** | 25.4 ms | 24.9 ms | 0% |

Pod-replacement resilience: killing one replica left the surviving replica serving uninterrupted on the shared configuration/key (all state lives in Postgres + Redis); no data-plane interruption was observed.

Standard-tier throughput is lower than the SQLite local smoke because every request persists accounting to Postgres and coordinates via Redis; the Standard numbers above are the production-representative baseline for capacity planning.

## Baseline Regression Gate

Save a JSON report from the reference build, then compare a candidate build with the same
topology, concurrency, prompt size, and policy configuration:

```sh
# reference run
go run ./cmd/loadbench --gateway http://127.0.0.1:18082 --key "$KEY" \
  --duration 10s --concurrency 8 --prompt-bytes 4096 --json --report baseline-chat.json

# candidate run (fails on SLO violations or configured baseline regressions)
go run ./cmd/loadbench --gateway http://127.0.0.1:18082 --key "$KEY" \
  --duration 10s --concurrency 8 --prompt-bytes 4096 --report candidate-chat.json \
  --baseline baseline-chat.json --max-rps-drop 5 --max-p99-increase 10 --max-p999-increase 20 --max-ttft-increase 10
```

Reports include p999 latency, concurrency/prompt settings, and timeout-bounded streaming
TTFT. Use `--stream` for SSE and repeat the matrix across Memory/Redis coordination,
guardrail modes, cache hit/miss, middleware on/off, and normal/slow/failing dependencies.
