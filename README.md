# Reverse Health Check

Minimal service that lets external jobs check in and be monitored by a separate tool.

## API

- `POST /:name` body accepts:
  - Go duration (e.g. `24h`, `15m`)
  - Integer seconds (e.g. `86400`)
  - RFC3339 timestamp (e.g. `2026-02-07T12:00:00Z`)
- `GET /:name` returns 200 if on time, 410 if overdue, 404 if unknown.

## Run locally

```bash
go run .
```

Example:

```bash
curl -X POST localhost:8080/backup -d "24h"
curl -i localhost:8080/backup
```

## Config

- `ADDR` (default `:8080`)
- `STORE_PATH` (default `./data/checkins.json`)

## Docker

```bash
docker build -t reverse-health-check .
docker run --rm -p 8080:8080 reverse-health-check
```
