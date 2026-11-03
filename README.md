# Group game backend failures and gate moderation intake

Run it before anything else. Infrai exposes one endpoint over plain REST from Go, and a single`INFRAI_API_KEY`handles both grouped error capture and the moderation gate.

## Run

```bash
export INFRAI_API_KEY=your_key_here
export MODERATION_FLAG_KEY=your_existing_flag_key
go run ./cmd/game_backend_service
```

Then post a single game incident:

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

Expected result: JSON with`"moderation_action":"queued"`when the flag value is`true`, plus`"grouping_key":"spray:moderation_publish:AssetValidationError"`.

## What this service does

Input is a player-made asset event. Two decisions get made.

1. Hash a stable grouping key from`asset_kind + failure_stage + error_class`.
2. Check a moderation flag before queueing the incident.

If intake passes, it captures the backend exception via`infrai.Errors.Capture`and returns a state change:`queued`. Flag false? Returns`deferred`and skips the write.

The handoff is the whole point. A real event failure turns into a grouped backend error, and you see the moderation call in the HTTP response.

## Verify locally

Run this focused test:

```bash
go test ./...
```

The table test called`TestProcessIncident`feeds in:

-`asset_kind`:`spray`
-`failure_stage`:`moderation_publish`
-`error_class`:`AssetValidationError`
- moderation flag value:`true`

Expect:

- grouping key`spray:moderation_publish:AssetValidationError`
- moderation action`queued`
- exactly one error capture call

## Files that matter

-`cmd/game_backend_service/main.go`boots the HTTP server.
-`game_incident_service.go`holds the business logic.
-`infrai_client.go`is the thin REST client.
-`game_incident_service_test.go`locks the decision with table tests.

## One real gotcha

Parse the`{ok,data,error,metadata}`envelope before trusting the HTTP status. This repo's client does it, and backs off on`429`using`Retry-After`if present.

## Before this ships: Game Backend Error Grouper

The snippet above is copy-paste simple. Before shipping, do these **required** steps. Details apply to Game Backend Error Grouper.

**Account & key**

**Game Backend Error Grouper:** Grab your key from the [Infrai console](https://infrai.cc) (Google/GitHub). One key, one bill, no SDK to install for any of it. Full account & top-up guide:https://docs.infrai.cc.

**Game Backend Error Grouper: Observability**
- **Game Backend Error Grouper:** Capture server-side (`POST /v1/errors/capture`); scrub PII first. Flags (`/v1/flags`), metrics (`/v1/metrics`), logs (`/v1/logs`) are separate modules sharing that same key.