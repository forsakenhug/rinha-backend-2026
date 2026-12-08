# Rinha de Backend 2026

[![Docker Compose smoke test](https://github.com/forsakenhug/rinha-backend-2026/actions/workflows/docker-smoke.yml/badge.svg?branch=main&event=push)](https://github.com/forsakenhug/rinha-backend-2026/actions/workflows/docker-smoke.yml)

A Go implementation of the [2026 fraud-scoring challenge](https://github.com/zanfranceschi/rinha-de-backend-2026/blob/cc744065b917ef7385d0c4ddb29a6bba920f412d/docs/en/README.md). It classifies each transaction from its five exact nearest neighbors. It does not train a model or store transactions.

## Quick start

Use Go 1.24 or newer, or Docker with the Compose plugin. The official reference data is a separate download. From Bash, run:

```sh
mkdir -p data
base=https://raw.githubusercontent.com/zanfranceschi/rinha-de-backend-2026/cc744065b917ef7385d0c4ddb29a6bba920f412d/resources
for file in normalization.json mcc_risk.json references.json.gz example-payloads.json; do
  curl -fLsS "$base/$file" -o "data/$file" || exit 1
done
```

The first three files are required by the API. `example-payloads.json` is only needed for the HTTP example, tests, and benchmark. Data stays out of Git and the container image.

### One process, without Docker

```sh
go run ./cmd/rinha -addr 127.0.0.1:9999 -data ./data
```

### Two replicas behind Nginx

```sh
docker compose config
docker compose up --build -d
curl -i http://127.0.0.1:9999/ready
```

Only Nginx is published to the host. The two APIs use the default bridge network and mount the data directory read-only. `RINHA_DATA_DIR` overrides `./data`, and `RINHA_PORT` overrides `9999`. The configured service limits add up to one CPU and 332 MiB (348 MB in decimal units).

## API

- `GET /ready` returns `503` while the index is loading and `200` once the replica can score requests.
- `POST /fraud-score` accepts a transaction in the official JSON format. Three or more fraud votes reject the transaction; a `fraud_score` of `0.6` is therefore not approved.
- The API rejects malformed transactions with `400` and request bodies larger than 32 KiB with `413`.

To score an official example after readiness returns `200`:

```sh
python -c 'import json; print(json.dumps(json.load(open("data/example-payloads.json"))[0]))' |
  curl -fsS -H 'Content-Type: application/json' --data-binary @- http://127.0.0.1:9999/fraud-score
```

## How the search works

`internal/features` maps each transaction to the challenge's 14-dimensional vector, including UTC time features and the two missing-history markers. `internal/search` packs the four-decimal reference coordinates into signed 16-bit integers; it does not round the query to that grid.

Each tree node bounds its reference vectors in a box. Search skips a box only when its minimum possible squared distance cannot improve the current five best results. Ties are broken by reference row order. The API streams the gzip file at startup, then publishes an immutable index to its HTTP handlers.

## Verification

```sh
go test ./...
go vet ./...
RINHA_DATA_FIXTURE="$PWD/data" RINHA_REFERENCE_FIXTURE="$PWD/data/references.json.gz" go test -count=1 ./...
```

The search tests compare against an independent exhaustive search. The optional fixture tests query the full million-row index and submit all 50 example transactions over HTTP. Those examples validate the HTTP contract, not classification accuracy on a labeled holdout.

To run the same Docker smoke test as GitHub Actions, first download the fixtures above, then run:

```sh
bash scripts/compose-smoke.sh
```

The script checks the actual CPU and memory limits, waits for each replica, and validates the response for all 50 examples through Nginx. It uses its own Compose project and tears it down on exit. Free port 9999 or set `RINHA_PORT` to an unused port. Run it with Bash and Python 3 on Linux (including WSL with Docker integration).

To run a longer benchmark and repeat after stopping one replica:

```sh
python scripts/bench.py data/example-payloads.json --workers 8 --rounds 16
docker compose stop api-a
python scripts/bench.py data/example-payloads.json --workers 8 --rounds 2
docker compose down
```

In a native Linux smoke run using Nginx 1.28 and a local DNS resolver, both replicas served traffic: 800/800 successful HTTP responses, about 2,834 requests/s, and 6 ms p95. After stopping one replica, the remaining instance served 100/100 requests. That native run did not apply Docker CPU or memory caps. The separate Docker smoke test checks the configured limits while scoring the examples. These are fixture-based smoke measurements, not official competition results.
