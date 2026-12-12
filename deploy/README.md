# Deploying

Everything runs on Google Cloud: one container image, three Cloud Run pieces and a Postgres. See `docs/design.md` §11.

| Piece | What | Runs |
| --- | --- | --- |
| `ats` (Cloud Run service) | Web panel, Telegram webhook, `/tick` | Always reachable; 1 warm instance during the event |
| `ats-poll` (Cloud Run job) | Scrapes the organizadora | Cloud Scheduler, on the posting cadence (`schedule.main` and `schedule.safety_net` in the config) |
| `ats-migrate` (Cloud Run job) | Migrations, and one-off admin commands (`invite`, `people`) | On every deploy, and by hand |
| `ats-tick` (Cloud Scheduler) | Calls `/tick` every minute: reminders, retries | During the event |
| Cloud SQL Postgres | All state | Smallest tier while preparing; dedicated core on the day |
| Cloud Storage bucket | Task archive (mounted at `/data`), database exports | Always |

`gcp.sh` was written without a GCP project at hand and has **not been run yet**. Read it, then try `up` on a scratch project.

## Before the season

```sh
export PROJECT=my-project TELEGRAM_TOKEN=123:abc TELEGRAM_BOT=my_ats_bot
export POLL_HEARTBEAT_URL=https://hc-ping.com/…  TICK_HEARTBEAT_URL=https://hc-ping.com/…   # optional, recommended
deploy/gcp.sh up
```

Then invite Fechamento (the links are in the job's logs) and let them invite everyone else the same way:

```sh
gcloud run jobs execute ats-migrate --region southamerica-east1 --wait --args=invite,-name,Ana,-role,fechamento
```

Set the dead-man checks (healthchecks.io or similar) to expect a ping every 5 minutes for the poller and every minute for the tick, during the gincana window.

## The day before

```sh
deploy/gcp.sh event
```

Moves Cloud SQL to a dedicated core, blocks maintenance for three days, keeps one server instance warm and resumes the schedulers. Then, from a laptop with the production environment:

```sh
ats check -db -live -send-test
```

## After

```sh
deploy/gcp.sh after   # cheap again, schedulers off
deploy/gcp.sh down    # export the database to the bucket, delete Cloud SQL
```

## Locally

`ats serve` and `ats poll` run anywhere with a Postgres:

```sh
make pg                                   # Postgres in a container on :55432
export ATS_DATABASE_URL=postgres://ats:ats@localhost:55432/ats ATS_CONFIG=config/liberato-2027.yaml
ats migrate
ats invite -name Ana -role fechamento     # prints the invite link
ats serve                                  # http://localhost:8080 (without ATS_TELEGRAM_TOKEN, messages are only logged)
ats poll -dry-run
```

As an emergency fallback, the same works on a laptop restored from the latest export in the bucket.
