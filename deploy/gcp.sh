#!/usr/bin/env bash
# Deploy auto-task-sheet on Google Cloud (Cloud Run + Cloud SQL + Cloud Storage).
#
#   deploy/gcp.sh up      create or update everything (safe to re-run)
#   deploy/gcp.sh event   the day before: dedicated Cloud SQL core, no maintenance, warm server, schedulers on
#   deploy/gcp.sh after   after the event: back to the cheapest tier, schedulers off
#   deploy/gcp.sh down    export the database to the bucket, then delete Cloud SQL and the schedulers
#
# UNTESTED: written without access to a GCP project. Read it before running,
# and run `up` on a scratch project first.
#
# Needs: gcloud (logged in), and these environment variables:
#   PROJECT            GCP project id
#   TELEGRAM_TOKEN     bot token from BotFather
#   TELEGRAM_BOT       bot username (for invite links), e.g. ats_bot
# Optional:
#   REGION (southamerica-east1), CONFIG (config/liberato-2027.yaml),
#   POLL_HEARTBEAT_URL, TICK_HEARTBEAT_URL (dead-man checks, e.g. healthchecks.io)
set -euo pipefail

: "${PROJECT:?set PROJECT}"
REGION="${REGION:-southamerica-east1}"
CONFIG="${CONFIG:-config/liberato-2027.yaml}"
NAME=ats
REPO="$REGION-docker.pkg.dev/$PROJECT/$NAME"
IMAGE="$REPO/ats:$(git describe --tags --always --dirty)"
SQL="$NAME-pg"
BUCKET="$PROJECT-$NAME"
SA="$NAME-runner@$PROJECT.iam.gserviceaccount.com"
TZ_GINCANA="America/Sao_Paulo"

g() { gcloud --project "$PROJECT" --quiet "$@"; }
exists() { "$@" >/dev/null 2>&1; }

secret() { # secret NAME VALUE: create or add a version
  local name=$1 value=$2
  if ! exists g secrets describe "$name"; then
    g secrets create "$name" --replication-policy=automatic
  fi
  printf '%s' "$value" | g secrets versions add "$name" --data-file=-
}

secret_once() { # secret_once NAME: random value, created only the first time
  local name=$1
  exists g secrets describe "$name" || secret "$name" "$(openssl rand -hex 24)"
}

service_url() { g run services describe "$NAME" --region "$REGION" --format='value(status.url)'; }

up() {
  : "${TELEGRAM_TOKEN:?set TELEGRAM_TOKEN}"
  : "${TELEGRAM_BOT:?set TELEGRAM_BOT}"
  g services enable run.googleapis.com sqladmin.googleapis.com cloudscheduler.googleapis.com \
    secretmanager.googleapis.com artifactregistry.googleapis.com storage.googleapis.com cloudbuild.googleapis.com

  exists g artifacts repositories describe "$NAME" --location "$REGION" ||
    g artifacts repositories create "$NAME" --repository-format=docker --location "$REGION"
  g builds submit --tag "$IMAGE" .

  exists g iam service-accounts describe "$SA" || g iam service-accounts create "$NAME-runner" --display-name "ats"
  for role in roles/cloudsql.client roles/secretmanager.secretAccessor roles/run.invoker; do
    g projects add-iam-policy-binding "$PROJECT" --member "serviceAccount:$SA" --role "$role" --condition=None >/dev/null
  done

  exists gcloud storage buckets describe "gs://$BUCKET" --project "$PROJECT" ||
    gcloud storage buckets create "gs://$BUCKET" --project "$PROJECT" --location "$REGION" --uniform-bucket-level-access
  gcloud storage buckets add-iam-policy-binding "gs://$BUCKET" --member "serviceAccount:$SA" --role roles/storage.objectAdmin >/dev/null

  # Cloud SQL: smallest shared core while preparing (see `event` for the day).
  if ! exists g sql instances describe "$SQL"; then
    g sql instances create "$SQL" --database-version=POSTGRES_17 --region "$REGION" --tier=db-f1-micro \
      --edition=ENTERPRISE --storage-size=10 --backup-start-time=05:00 --enable-point-in-time-recovery
    g sql databases create ats --instance "$SQL"
    local pass; pass=$(openssl rand -hex 24)
    g sql users create ats --instance "$SQL" --password "$pass"
    secret ats-database-url "postgres://ats:$pass@/ats?host=/cloudsql/$PROJECT:$REGION:$SQL"
  fi

  secret ats-telegram-token "$TELEGRAM_TOKEN"
  secret_once ats-webhook-secret
  secret_once ats-tick-secret
  [ -n "${POLL_HEARTBEAT_URL:-}" ] && secret ats-poll-heartbeat "$POLL_HEARTBEAT_URL"
  [ -n "${TICK_HEARTBEAT_URL:-}" ] && secret ats-tick-heartbeat "$TICK_HEARTBEAT_URL"

  local common=(--image "$IMAGE" --region "$REGION" --service-account "$SA"
    --add-cloudsql-instances "$PROJECT:$REGION:$SQL"
    --add-volume "name=archive,type=cloud-storage,bucket=$BUCKET"
    --add-volume-mount "volume=archive,mount-path=/data"
    --set-env-vars "ATS_CONFIG=/$CONFIG,ATS_ARCHIVE_DIR=/data,ATS_TELEGRAM_BOT=$TELEGRAM_BOT")
  local secrets="ATS_DATABASE_URL=ats-database-url:latest,ATS_TELEGRAM_TOKEN=ats-telegram-token:latest"

  # One-off migration job, run on every deploy.
  g run jobs deploy "$NAME-migrate" "${common[@]}" --set-secrets "$secrets" --args migrate --max-retries 0 --task-timeout 300
  g run jobs execute "$NAME-migrate" --region "$REGION" --wait

  # The server: panel, Telegram webhook, /tick.
  local srv_secrets="$secrets,ATS_TELEGRAM_WEBHOOK_SECRET=ats-webhook-secret:latest,ATS_TICK_SECRET=ats-tick-secret:latest"
  exists g secrets describe ats-tick-heartbeat && srv_secrets="$srv_secrets,ATS_TICK_HEARTBEAT_URL=ats-tick-heartbeat:latest"
  g run deploy "$NAME" "${common[@]}" --set-secrets "$srv_secrets" --args serve \
    --allow-unauthenticated --min-instances 0 --max-instances 1 --concurrency 200 --timeout 3600 --cpu 1 --memory 512Mi
  local url; url=$(service_url)
  g run services update "$NAME" --region "$REGION" --update-env-vars "ATS_PUBLIC_URL=$url"
  g run services update "$NAME" --region "$REGION" --args serve,-set-webhook

  # The poller: a job, started by Cloud Scheduler on the posting cadence.
  local poll_secrets="$secrets"
  exists g secrets describe ats-poll-heartbeat && poll_secrets="$poll_secrets,ATS_HEARTBEAT_URL=ats-poll-heartbeat:latest"
  g run jobs deploy "$NAME-poll" "${common[@]}" --set-secrets "$poll_secrets" --args poll \
    --max-retries 0 --task-timeout 240 --cpu 1 --memory 512Mi

  local run_uri="https://run.googleapis.com/v2/projects/$PROJECT/locations/$REGION/jobs/$NAME-poll:run"
  local main safety
  main=$(yq_get '.schedule.main')
  safety=$(yq_get '.schedule.safety_net')
  scheduler_job "$NAME-poll-main" "$main" --uri "$run_uri" --http-method POST --oauth-service-account-email "$SA"
  [ -n "$safety" ] && scheduler_job "$NAME-poll-safety" "$safety" --uri "$run_uri" --http-method POST --oauth-service-account-email "$SA"
  local tick; tick=$(g secrets versions access latest --secret ats-tick-secret)
  scheduler_job "$NAME-tick" "* * * * *" --uri "$url/tick" --http-method POST --headers "X-Tick-Secret=$tick"
  pause_schedulers

  echo
  echo "Panel: $url"
  echo "Invite people by running the migrate job with other arguments, e.g.:"
  echo "  gcloud run jobs execute $NAME-migrate --region $REGION --wait --args=invite,-name,Ana,-role,fechamento"
  echo "  (the invite links are in the job's logs)"
  echo "Schedulers are paused; run '$0 event' the day before the gincana."
}

yq_get() { # read a scalar from the config without extra tools
  grep -E "^\s*${1#.schedule.}:" "$CONFIG" | head -1 | sed -E 's/^[^:]+:\s*"?([^"#]*)"?.*/\1/' | sed 's/[[:space:]]*$//'
}

scheduler_job() { # scheduler_job NAME CRON ARGS...
  local name=$1 cron=$2; shift 2
  if exists g scheduler jobs describe "$name" --location "$REGION"; then
    g scheduler jobs update http "$name" --location "$REGION" --schedule "$cron" --time-zone "$TZ_GINCANA" "$@"
  else
    g scheduler jobs create http "$name" --location "$REGION" --schedule "$cron" --time-zone "$TZ_GINCANA" "$@"
  fi
}

pause_schedulers() {
  for j in "$NAME-poll-main" "$NAME-poll-safety" "$NAME-tick"; do
    exists g scheduler jobs pause "$j" --location "$REGION" || true
  done
}

resume_schedulers() {
  for j in "$NAME-poll-main" "$NAME-poll-safety" "$NAME-tick"; do
    exists g scheduler jobs resume "$j" --location "$REGION" || true
  done
}

event() {
  # Shared-core instances have no SLA: use the smallest dedicated core, and
  # keep Google's maintenance away from the event.
  g sql instances patch "$SQL" --tier=db-custom-1-3840
  local today; today=$(date -u +%Y-%m-%d)
  local until; until=$(date -u -d '+3 days' +%Y-%m-%d)
  g sql instances patch "$SQL" --deny-maintenance-period-start-date="$today" \
    --deny-maintenance-period-end-date="$until" --deny-maintenance-period-time=00:00:00
  g run services update "$NAME" --region "$REGION" --min-instances 1 --no-cpu-throttling
  resume_schedulers
  echo "Event mode on. Run 'ats check -db -live -send-test' against production now."
}

after() {
  pause_schedulers
  g run services update "$NAME" --region "$REGION" --min-instances 0 --cpu-throttling
  g sql instances patch "$SQL" --tier=db-f1-micro
}

down() {
  pause_schedulers
  local stamp; stamp=$(date -u +%Y%m%dT%H%M%SZ)
  g sql export sql "$SQL" "gs://$BUCKET/backups/ats-$stamp.sql.gz" --database ats
  echo "Exported to gs://$BUCKET/backups/ats-$stamp.sql.gz"
  for j in "$NAME-poll-main" "$NAME-poll-safety" "$NAME-tick"; do
    exists g scheduler jobs delete "$j" --location "$REGION" || true
  done
  g sql instances delete "$SQL"
  echo "Cloud SQL deleted. The bucket (archive and backups) and the Cloud Run service stay."
}

case "${1:-}" in
  up) up ;;
  event) event ;;
  after) after ;;
  down) down ;;
  *) sed -n '2,20p' "$0"; exit 2 ;;
esac
