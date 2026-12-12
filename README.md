# auto-task-sheet (`ats`)

Gincana tooling for one equipe: watches the organizadora's website for new tasks, gets each one to the right setor and to Fechamento within minutes (Telegram now, a sideloaded Android app later), and gives Fechamento one web panel for the whole day: kanban, confirmations, lotes and the Ficha de Lote, deliveries and Líderes Gerais, avisos and the placar.

- Design and decisions: [docs/design.md](docs/design.md)
- Deploying: [deploy/README.md](deploy/README.md)
- The 2025 version lives on the `master` branch.

## What's in the box

One Go binary, `ats`:

| Command | What |
| --- | --- |
| `ats poll` | One scheduled scrape: discover, record, fetch, parse, archive, notify (`-dry-run` only logs) |
| `ats serve` | Web panel, Telegram webhook, `/tick` (reminders, retries) |
| `ats migrate` | Database migrations and config sync |
| `ats invite` / `ats people` | Add people with roles; list them |
| `ats check` | Validate config; `-db`, `-live` (read the real site), `-send-test` (message every chat) |
| `ats replay file.html` | Parse a saved task list or page and print the result |

The panel is server-rendered Go templates with htmx, SortableJS and Server-Sent Events. No frontend build; everything is embedded in the binary.

## Development

Needs Go and podman (or docker) for a test Postgres.

```sh
make test     # starts Postgres on :55432 if needed, runs everything with -race
make cover    # same, with total coverage
make build    # bin/ats
```

Database tests use `ATS_TEST_DATABASE_URL` and get their own throwaway schema each, so they run in parallel. Without it they're skipped.

## Layout

```
cmd/ats/              main
internal/config/      per-gincana YAML, strict validation
internal/domain/      who may change what (pure rules)
internal/source/      organizadora interface; blackout/ implementation
internal/db/          Postgres schema, migrations, queries
internal/app/         application service: every change goes through here
internal/poll/        the poller pipeline
internal/notify/      outbox dispatcher, Telegram client, message templates
internal/bot/         Telegram webhook
internal/web/         panel (handlers, templates, static)
internal/tick/        /tick endpoint
internal/archive/     task archive storage
internal/heartbeat/   dead-man pings
internal/cli/         the ats command line
config/               one YAML per gincana
deploy/               Google Cloud deployment
testdata/             organizadora fixtures
```
