# Build a small stock-order routing service

Imagine this service sitting between a customer-facing trading app and an
external broker. In this exercise, an order means a customer's request to buy
or sell TSMC shares, symbol `2330`.

Using the supplied simulated broker, create the service you think should
accept that stock order, send it to the broker, and report the result. Keep the
scope to this one order flow.

## Starter project

Use this project as your starting point and return the complete project or
repository when you are finished. Feel free to add, remove, or reorganize
the gateway implementation as you think is appropriate. It is a starting
point, not a prescribed solution or architecture.

The project includes customer types in `contract/types.go`, a gateway shell in
`cmd/gateway`, and a simulated broker in `simulator/broker.go`. Nothing connects
to a real broker. The starter requires Go 1.23 or newer.

## Fixed interfaces

Keep these supplied interfaces working so we can run every submission in the
same way:

- `POST /v1/orders` accepts `contract.PlaceOrderRequest` and returns an order;
- `GET /v1/orders/{id}` returns a previously accepted order;
- `GET /healthz` returns HTTP 200 when the gateway is ready;
- `cmd/gateway` runs using `GATEWAY_HTTP_ADDR`, `BROKER_URL`, and
  `GATEWAY_DATA_DIR`;
- `brokerapi` and the supplied broker simulator remain the external contract.

The internal state model, storage, concurrency, recovery, package structure,
tests, and operational behavior are yours to decide. Once the gateway returns
an order resource, that order's identity, status, and idempotency must remain
truthful after the process restarts with the same `GATEWAY_DATA_DIR`. An
external database is not required.

Customer requests can repeat or overlap. Exact retries should preserve one
logical order. Reusing a `client_request_id` with different order terms must
not silently change the original order. Quantity must be a positive whole
number.

The broker can reject an order, be unavailable, or accept an order even when
its placement response is not received. A request the gateway refuses before
accepting may return a clear error without creating an order. Do not assume
every request has a certain outcome.

The task is intentionally open-ended. Consider anything you believe matters,
including details not specified in the brief.

## Deliverables

1. A private repository link and a ZIP of the complete runnable project.
2. This README updated with the submission notes below.
3. A short screen recording, no more than 5 minutes, walking through what you
   built. An unedited terminal recording is enough.

## Time and AI

Spend 1 to 3 hours total, including implementation, README notes, and the
recording. AI usage is welcome.

## FAQ

### How should I share the code?

Send a private GitHub repository link with `jm-ceno` added as a collaborator,
plus a ZIP of the complete project. Do not make the repository public. If you
cannot use GitHub, let the recruiter know and send the ZIP.

## Run

Run the supplied broker:

```bash
go run ./cmd/broker-sim -addr 127.0.0.1:9091
```

Build and run the gateway:

```bash
go build -o order-gateway ./cmd/gateway
GATEWAY_HTTP_ADDR=127.0.0.1:8080 \
BROKER_URL=http://127.0.0.1:9091 \
GATEWAY_DATA_DIR=./data \
./order-gateway
```

Change the broker mode with `POST http://127.0.0.1:9091/__control`. Available
modes are `normal`, `reject`, `accept_then_timeout`, and `unavailable`. Inspect
its observed calls and unique orders with `GET /__stats`.

## Submission notes

### How to run

Start the supplied broker simulator:

```bash
go run ./cmd/broker-sim -addr 127.0.0.1:9091
```

In another terminal, build and run the gateway:

```bash
go build -o order-gateway ./cmd/gateway
GATEWAY_HTTP_ADDR=127.0.0.1:8080 \
BROKER_URL=http://127.0.0.1:9091 \
GATEWAY_DATA_DIR=./data \
./order-gateway
```

Place an order:

```bash
curl -i -X POST http://127.0.0.1:8080/v1/orders \
  -H 'Content-Type: application/json' \
  -d '{
    "account_id": "acct_001",
    "client_request_id": "req-001",
    "symbol": "2330",
    "side": "buy",
    "quantity": "1000"
  }'
```

Then fetch it by the returned order `id`:

```bash
curl -i http://127.0.0.1:8080/v1/orders/{id}
```

### What I built

The gateway stores orders in `GATEWAY_DATA_DIR/orders.json`. On startup it
loads that file and rebuilds its in-memory indexes, so order identity, status,
and idempotency survive process restarts with the same data directory.

Idempotency is keyed by `client_request_id`. An exact retry returns the same
logical order without resubmitting to the broker. Reusing the same
`client_request_id` with different order terms returns `409
idempotency_conflict`.

Broker outcomes are mapped into the customer-facing order state:

- Accepted broker orders become `working`.
- Broker rejections become `rejected`.
- If placement times out, the gateway immediately looks up the stable
  `route_id`; if lookup finds the broker order, the local order is reconciled.
- If the broker result cannot be confirmed, the local order is kept as
  `reconcile_required`.
- `GET /v1/orders/{id}` also attempts broker lookup for `reconcile_required`
  orders and saves the reconciled result when successful.

All API errors are returned as `contract.ErrorResponse`.

### Unfinished or simplified

- There is no background reconciliation worker; reconciliation happens after a
  placement timeout and opportunistically on `GET` for `reconcile_required`
  orders.
- The request model is limited to the exercise flow: symbol `2330`, side `buy`
  or `sell`, and positive whole-number quantity strings.

### AI usage

I used Codex to analyze the project, debug, and come up with edge test cases.
