# ShortsYou_Server

Go backend for the ShortsYou platform.

## Stack

- **Language** — Go 1.22
- **Router** — Gin
- **Database** — MongoDB Atlas (free M0)
- **Queue** — Upstash Redis via Asynq
- **LLM** — Groq (6 keys) + Gemini (2 keys) with round-robin rotation

## Quick start

```bash
cp .env.example .env
# fill in credentials — see .env.example

go mod download
make run
```

## Commands

```
make build    compile binary to bin/
make run      build and run
make test     run all tests with race detector
make tidy     tidy go modules
make clean    remove build artifacts
```

## YouTube downloads

Video and audio ingestion uses `yt-dlp` with a resilient multi-client strategy
(`tv_embedded`, `mweb`, `web_safari`, and `android`). This eliminates bot verification
challenges on public sessions without requiring browser cookie export (`YOUTUBE_COOKIES_BASE64`).

If deploying on cloud datacenters (Render, AWS, GCP) where YouTube blocks datacenter
IP subnets, you can optionally configure a rotating proxy via `YOUTUBE_PROXY` or
standard `HTTP_PROXY` environment variables. No cookies or accounts are required.

## Transcription and analysis integration

The server treats ML work as an asynchronous, callback-driven pipeline. Configure
the friend service without committing its bearer token:

```bash
ML_NLP_SERVICE_URL=https://shortsyou.onrender.com/api/v1
ML_API_KEY=your_transcription_service_bearer_token
BASE_URL=https://shortsyou-server.onrender.com
INTERNAL_API_KEY=a-long-shared-callback-secret
```

For each video the server sends `/transcribe` `job_id`, `videoId`, `userId`,
`audioUrl`, and `language`. Once a transcript is ready, the ML service must POST
the transcript to `BASE_URL/api/internal/transcription/done`; the Go server then
persists the full word timestamps and starts `/analyze`. Analysis must POST its
results to `BASE_URL/api/internal/analysis/done`.

Callbacks are authenticated with either `X-Internal-Key`,
`X-Internal-API-Key`, or `Authorization: Bearer <INTERNAL_API_KEY>`. Both callback
URLs must be public HTTPS URLs reachable by the Render service. The pasted ML
router only acknowledges `/transcribe`; if its background service does not send
the transcription callback, it needs that callback added before the pipeline can
complete—the database entry in the ML service alone is not visible to this Go
server.


## Team dashboards and presence

Owners can grant Editor or Viewer access in **Settings → Team & Access**. Members
sign in with the invited Google email and select a dashboard. Existing accounts
must sign in again once to establish verified-email status before claiming an
invitation. Granting access does not send email. Only owners can manage membership
or account connections; editors manage content and viewers have read-only API
access. Removing access takes effect on the next API request; active presence
connections recheck membership every five seconds.

The actor remains the JWT user. `X-Workspace-ID` selects a content owner only after
membership validation. Existing content and processing jobs retain their original
`userId`; there is no content migration. Team records use a new `team_members`
collection with indexes ensured at startup. Requests log actor and workspace IDs.
`GET /api/v1/auth/me` always returns the signed-in actor.

Deploy backend support before the updated frontend. The backend's configured
`ALLOWED_ORIGINS` must include the exact frontend origin, and its reverse proxy
must support WebSocket upgrades at `/api/v1/presence`. The socket authenticates
with its first message, never a JWT in the URL. Redis Pub/Sub relays ephemeral
presence between replicas using a separate pool; no cursor positions are stored
in MongoDB. Local peers communicate without a Redis round trip. Updates are
limited to about 15/sec per browser, coalesced for Redis, and bounded for slow
clients (32 connections per workspace per server, 1,000 total per server).

The workspace chooser performs a full navigation to isolate query caches and
in-flight requests. Editor drafts and preferences are scoped to actor/workspace.
Named cursors appear on the same content route; account settings are excluded.
Saved mutations invalidate other viewers' lists. Unsaved editor timelines remain
personal drafts; simultaneous timeline editing is not implemented. Clip PATCH
requests in workspace mode require `If-Match` containing the `updatedAt` value
loaded with the clip; a stale version returns 409. API callers pass that value as
`expectedUpdatedAt` to `api.updateClip`.

Validation: `go test -race ./internal/workspace ./internal/handler` includes actual
WebSocket authentication, identity spoofing, revocation, origin rejection,
workspace isolation, role checks, and bounded cursor queues. Use Node 22 for the
frontend and its build workers. Before production rollout, verify with two real
Google accounts on the deployed backend and measure latency under expected team
load; local tests cannot establish production latency or hosting capacity.
