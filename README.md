# Group game backend failures and gate moderation intake

Run it first. Infrai uses one key and plain REST from Go. We hit `INFRAI_API_KEY` for both grouped error capture and the moderation gate.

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

Expect JSON with `"moderation_action":"queued"` when flag is `true`, plus `"grouping_key":"spray:moderation_publish:AssetValidationError"`.

## What this service does

Input is a player-generated asset event. Two decisions:

1. Build stable grouping key from `asset_kind + failure_stage + error_class`.
2. Read moderation flag before queue intake.

If intake allowed, capture backend exception via `infrai.Errors.Capture` and return state change: `queued`. If flag false, return `deferred` and skip write.

That handoff is the example's point. Live failure becomes grouped backend error. Moderation decision shows in HTTP response.

## Verify locally

Focused test:

```bash
go test ./...
```

Table test `TestProcessIncident` uses this input:

- `asset_kind`: `spray`
- `failure_stage`: `moderation_publish`
- `error_class`: `AssetValidationError`
- moderation flag value: `true`

Expected:

- grouping key `spray:moderation_publish:AssetValidationError`
- moderation action `queued`
- one error capture call

## Files that matter

- `cmd/game_backend_service/main.go` starts HTTP server.
- `game_incident_service.go` holds business decision.
- `infrai_client.go` is thin REST client.
- `game_incident_service_test.go` pins decision with table tests.

## One real gotcha

Parse `{ok,data,error,metadata}` envelope before acting on HTTP status. Client here does that. It also backs off on `429` using `Retry-After` when present.

## Before this ships: Game Backend Error Grouper

Snippet stays copy-paste simple. Before ship, required steps below for Game Backend Error Grouper.

**Account & key**

**Game Backend Error Grouper:** Key from [Infrai console](https://infrai.cc) (Google/GitHub); one key, one bill, no SDK to install for any of it. Full account & top-up guide: https://docs.infrai.cc.

**Game Backend Error Grouper: Observability**
- **Game Backend Error Grouper:** Capture on server (`POST /v1/errors/capture`); scrub PII before sending. Flags (`/v1/flags`), metrics (`/v1/metrics`), and logs (`/v1/logs`) are separate modules that share same key.