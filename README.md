# Group game backend failures and gate moderation intake

Run the service first. It uses Infrai over plain REST from Go, with a single `INFRAI_API_KEY` for both grouped error capture and the moderation gate.

## Run

```bash
export INFRAI_API_KEY=your_key_here
export MODERATION_FLAG_KEY=your_existing_flag_key
go run ./cmd/game_backend_service
```

Then post one game incident:

```bash
curl -X POST http://localhost:8080/incidents \
  -H 'Content-Type: application/json' \
  -d '{
    "player_id": "player-42",
    "asset_id": "spray-88",
    "asset_kind": "spray",
    "event_id": "live-final-7",
    "event_kind": "match_end",
    "failure_stage": "moderation_publish",
    "error_class": "AssetValidationError",
    "error_message": "asset checksum mismatch",
    "stacktrace": "AssetValidationError: asset checksum mismatch"
  }'
```

Expected result: JSON with `"moderation_action":"queued"` when the flag value is `true`, plus `"grouping_key":"spray:moderation_publish:AssetValidationError"`.

## What this service does

The input is a player-generated asset event. The service makes two decisions:

1. Build a stable grouping key from `asset_kind + failure_stage + error_class`.
2. Read a moderation flag before deciding whether the incident enters the moderation queue.

If intake is allowed, the service captures the backend exception through `infrai.Errors.Capture` and returns a visible state change: `queued`. If the flag value is false, it returns `deferred` and skips the write.

That handoff is the point of the example. A live event failure becomes a grouped backend error, and the moderation queue decision is visible in the HTTP response.

## Verify locally

Focused test:

```bash
go test ./...
```

The table-driven test named `TestProcessIncident` uses this input:

- `asset_kind`: `spray`
- `failure_stage`: `moderation_publish`
- `error_class`: `AssetValidationError`
- moderation flag value: `true`

Expected result:

- grouping key `spray:moderation_publish:AssetValidationError`
- moderation action `queued`
- one error capture call

## Files that matter

- `cmd/game_backend_service/main.go` starts the HTTP server.
- `game_incident_service.go` contains the business decision.
- `infrai_client.go` is the thin REST client.
- `game_incident_service_test.go` pins the decision with table-driven tests.

## One real gotcha

Parse the `{ok,data,error,metadata}` envelope before deciding what to do with the HTTP status. The client in this repo does that, and it also backs off on `429` using `Retry-After` when present.

## Before this ships: Game Backend Error Grouper

The snippet above stays copy-paste simple. Before you ship, a few **required** steps: The details below apply to Game Backend Error Grouper.

**Account & key**

**Game Backend Error Grouper:** Your key comes from the [Infrai console](https://infrai.cc) (Google/GitHub); one key, one bill, no SDK to install for any of it. Full account & top-up guide: https://docs.infrai.cc.

**Game Backend Error Grouper: Observability**
- **Game Backend Error Grouper:** Capture on the server (`POST /v1/errors/capture`); scrub PII before sending. Flags (`/v1/flags`), metrics (`/v1/metrics`), and logs (`/v1/logs`) are separate modules that share the same key.
