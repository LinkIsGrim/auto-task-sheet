# auto-task-sheet v2: design

Status: draft for review (2026-12-12). Replaces the 2025 sniffer, the unbuilt gRPC API server and the unbuilt web UI.

## 1. Goal

During a gincana, the organizer (currently Blackout) posts tasks on their website. We want every new task, and every revision of a task, to reach:

- **everyone on the team**, on their phones, within a couple of minutes of posting: a sideloaded Android app (loud, preconfigured notifications) plus Telegram (iOS, and everyone as a fallback);
- **fechamento** (the HQ crew that tracks tasks, batches and deliveries) as a card on a visual board (Vikunja);
- **an archive** (raw HTML, PDF snapshot, parsed data) that survives anything else going wrong.

### Priorities

1. **Uptime.** In 2025 the scraper broke mid-gincana and Vikunja had uptime problems. Missing tasks during the event is the failure that matters; everything else is secondary.
2. **Simplicity of operation.** No servers to babysit, no IPs to update, no manual steps mid-event.
3. Performance does not matter beyond "within a couple of minutes".

### Non-goals

- A custom web UI or API server (the old `server/`, `web/`, `proto/` plan). Vikunja covers fechamento's needs.
- LLM-based extraction. Parsing is deterministic; an LLM may later add summaries, never on the critical path.
- An iOS app. iOS users stay on Telegram.
- A task-management app on the phone. The Android app (v1) only notifies; fechamento manages tasks in Vikunja.

## 2. What went wrong in 2025

Reading the old `sniffer/` code, the process could die or freeze silently:

| Cause | Where |
| --- | --- |
| Panics with no recovery: `rod.Must*`, nil `res` in `getJWTAuth`, nil `Receivers` entry, `idMatcher…[0][1]` | `internal/blackout/task.go`, `pkg/vikunja/task_poster.go`, `pkg/telegram/messenger.go`, `internal/blackout/task_list.go` |
| No timeouts on HTTP or Chrome; one hung request froze the loop | `http.DefaultClient`, rod page loads |
| Unbuffered channels; a stuck Telegram or Vikunja call blocked the watcher and everything behind it | `pkg/watcher/notify.go` |
| Retries every 5s forever on a failing send | watcher + telegram |
| Config mismatches only discovered at runtime (`"Esportivas"` vs `"Esportiva"`; batch parsed as `"Lote 1"` instead of `"1"`) | `receivers.json`, `GetBatch` |
| Self-hosted Vikunja on a VM whose IP changed, hardcoded in source | `vikunja_host` |
| Nobody noticed: a dead or frozen process looked exactly like "no new tasks" | — |

Every rule in §6 exists because of a row in this table.

## 3. Who uses what

| Who | Interface | Where they are |
| --- | --- | --- |
| Whole team, Android | Android app (sideloaded `.apk`): new tasks, revisions, status changes, deadline reminders, on channels they can't accidentally mute | Anywhere, mobile data |
| Whole team, iOS (and fallback for everyone) | Telegram: same messages | Anywhere, mobile data |
| Fechamento | Vikunja board (kanban by status, labels by sector and batch, saved filters) | HQ, one LAN |
| Admin (you) | Admin Telegram chat for alerts; CLI for setup and checks | Anywhere |

## 4. Architecture

Two halves that never need to accept inbound connections from each other.

```
┌──────────────────────── GCP (cloud) ────────────────────────┐
│                                                             │
│  Cloud Scheduler ──► Cloud Run Job "poller" (fresh run,     │
│   1-59/5 * * * *        exits when done)                    │
│   3-59/5 * * * *          │                                 │
│                           ├─► Blackout website (scrape)     │
│                           ├─► Telegram (sector chats)       │
│                           ├─► FCM (Android app topics)      │
│                           ├─► heartbeat ping (dead-man)     │
│                           ▼                                 │
│                     Cloud Storage bucket                    │
│                      ├─ state/poller.db   (SQLite)          │
│                      ├─ events/…          (task feed)       │
│                      ├─ archive/…         (HTML, PDF, JSON) │
│                      └─ backups/…         (Vikunja backups) │
└───────────────────────────▲─────────────────────────────────┘
                            │ outbound only
┌──────────────── HQ LAN (Raspberry Pi / laptop) ─────────────┐
│                           │                                 │
│   relay ──────────────────┘ pulls events, pushes backups    │
│     │  ▲                                                    │
│     │  └─ Vikunja webhooks (localhost)                      │
│     ▼                                                       │
│   Vikunja (SQLite) ◄── fechamento's browsers                │
│     relay ──► Telegram + FCM (status changes)               │
└─────────────────────────────────────────────────────────────┘
```

Consequences:

- If HQ loses power or internet, **Telegram and app notifications keep flowing** from the cloud. Vikunja catches up from the event feed when the Pi is back.
- If the cloud poller fails, the heartbeat stops and the admin gets alerted (§7). Nothing on the LAN can mask it.
- No tunnel, port forwarding, public IP or domain is needed for the LAN side.

## 5. Components

### 5.1 Poller (cloud)

A single Go binary run as a **Cloud Run Job**. Each execution is short-lived: scrape, process, deliver, exit. A frozen process is impossible by construction; a stuck run hits the job timeout and is killed, and the next scheduled run starts clean.

#### Schedule

Blackout posts on 5-minute marks (HH:00, :05, :10, …).

- **Main run:** `1-59/5 * * * *` → :01, :06, :11, …
- **Burst inside each main run:** scrape at roughly +0s, +40s, +80s, then exit. Catches posts that land a little late.
- **Safety net:** `3-59/5 * * * *` → one scrape at :03, :08, …, for off-cadence posts (corrections, re-posts).
- Schedulers are enabled only during the gincana window (deploy script toggles them).
- All of the above lives in config.
- Every discovered task logs **discovery delay** = discovered_at − posted_at (the list shows Data/Horário). Use it to tune the offset.

#### Pipeline per run

1. **Lock.** Acquire `state/lock` in GCS via generation-match precondition. If held and not expired, exit (prevents overlapping runs).
2. **Load state.** Download `state/poller.db` (SQLite) and remember its generation.
3. **Discover.** For each configured organizer category, POST to `ajax/loadtask.php` and parse the `listaTarefas` table into (category, number, title, organizer UUID, posted date/time). Also fetch `todos` once as a cross-check: a task present in `todos` but in no configured category is reported as **unmapped** (admin alert, routed to a default sector) instead of silently ignored.
   - The list's category column is an icon, not text, which is why we fetch per category. 11 small requests per scrape is fine.
4. **Diff.** New organizer UUID for a known task number = new revision. Unknown number = new task.
5. **Fetch + archive** (per new task/revision, each with its own timeout): raw task page HTML, plus a PDF snapshot via headless Chrome. Chrome is started per run with a hard timeout and killed afterwards. **The PDF is best-effort**: if it fails, the task still proceeds and the snapshot is retried next run.
6. **Parse** (deterministic, §5.2). Result has a status: `ok`, `partial` (some fields missing) or `failed`.
7. **Record.** Write task + revision rows; enqueue deliveries (Telegram per configured chat; one event for the relay).
8. **Deliver.** Process the outbox: send pending Telegram messages and FCM pushes, write pending events to `events/`. Each delivery has attempts, `next_attempt_at` with backoff, and the external ID it got (Telegram `message_id`). A revision **replies to** the original Telegram message, so the history stays threaded.
9. **Telegram commands.** Read `getUpdates` (offset kept in state) for admin commands such as `/tarefa <link>` (manual injection, see §6) and `/status`.
10. **Save state.** Upload `poller.db` with generation-match. Release the lock.
11. **Heartbeat.** Ping the dead-man service with success or failure.

Delivery is at-least-once: a crash between "Telegram accepted" and "state saved" can duplicate one message. Acceptable; losing one is not.

#### Why SQLite-in-GCS for state

- One bucket holds state, feed, archive and backups. No Firestore or Cloud SQL to provision or pay for.
- The same code runs locally against a plain file (development, laptop fallback).
- One writer at a time, enforced by the lock and the generation precondition.
- The database is small (hundreds of tasks per gincana).

Alternative if this proves awkward: Firestore (free tier). Decide in phase 2.

### 5.2 Parsing

Deterministic, per organizer template. Each organizer has dedicated header/footer areas; the parser targets those.

Order of attempts:

1. **HTML** (Blackout today): task page `div.rodape` → table. Row 2 = delivery info (batch "Lote N", deadlines), row 3 = scoring. Title, number and link come from the list.
2. **PDF text layer**, if a task is posted as a PDF.
3. **OCR (Tesseract) on cropped template regions**, if a task is only an image.

Parsed fields: number, title, organizer category → our sector, batch (`0` = no batch), delivery start/end, max points / scoring text, link, posted at.

Rules:

- Required fields: number, title, link, sector. Anything else missing → `partial`, never blocks delivery.
- Batch regex captures the **number** (`Lote (\d+)` → group 1). Covered by a test.
- Every parser is tested against saved samples in `testdata/blackout/` (see its README): HTML fixtures and the Wayback Machine captures listed there. The 2024 PDFs there are browser printouts of Blackout's HTML task pages (image-only), useful as layout reference.

Only step 1 and the fixtures are needed for phase 1. Blackout's tasks so far are HTML pages; PDF/OCR only if a task arrives in another form (open question §11).

### 5.3 Telegram

Telegram is the channel for iOS users and the fallback for everyone. The Android app (§5.4) is the primary channel for Android users.

- One bot. Token in Secret Manager.
- Messages in Portuguese. Template per message kind: new task, revision, parse failure ("falha ao ler detalhes, abra o link"), status change, deadline reminder.
- Routing by **sector ID** from config, never by display name. Each sector has an "all tasks" chat plus batch / no-batch chats (as in 2025).
- **Config is validated at startup and at deploy**: every sector the source can emit must have a route, every chat ID must be reachable (`check` command, §8). A mismatch fails the deploy, not the gincana.
- An admin chat receives operational alerts (§7).
- Respect Telegram rate limits (~20 msgs/min per group): the outbox simply defers.

### 5.4 Android app

A small native app (Kotlin), distributed as a signed `.apk` that people sideload. Its whole job in v1 is to make notifications **loud, correctly configured and hard to mute by accident**, which Telegram can't guarantee (people mute groups or the whole app).

#### Push delivery: Firebase Cloud Messaging (FCM)

- Works for sideloaded apps on any phone with Google Play Services (nearly all Android phones sold in Brazil; Huawei phones without Google services fall back to Telegram).
- Free. Sent from the poller and relay with the HTTP v1 API, authenticated by the same GCP service account. No extra server.
- **Topics**: one per sector (`sector-artistica`, …), plus `all`, plus `admin` (errors and alerts). The app subscribes to topics; the senders never need a device list.
- **High-priority data messages**, so they wake the phone from Doze, and the app (not the system) decides channel, sound and text. Every push results in a visible notification (Android deprioritizes apps whose high-priority pushes show nothing).

#### Notification channels

| Channel | Used for | Behavior |
| --- | --- | --- |
| Novas tarefas | New tasks and revisions for the user's sectors | Alarm-style: `USAGE_ALARM` sound, `CATEGORY_ALARM`, vibration, bypasses DND when the user granted DND access |
| Prazos | Internal-deadline and batch reminders | Same as above |
| Status | Status changes from fechamento | Normal priority |
| Erros | Operational alerts (`admin` topic only, admins only) | High priority |

Android always lets the user turn a channel off; the app can't prevent that, but it can **detect** it (next section).

#### Onboarding and health screen

The point of the app: one screen that walks through every setting and shows green/red for each, re-checked whenever the app opens.

- Pick sector(s) → subscribes to topics.
- Notification permission (Android 13+).
- Each channel enabled and at the expected importance.
- Do Not Disturb access (lets alarm-style channels bypass DND).
- Battery-optimization exemption, plus links to OEM-specific autostart settings (Xiaomi, Motorola and Samsung kill background apps aggressively).
- **"Testar notificação"** button: asks the cloud to send a real FCM push to this device, proving the whole path end to end.

Later option: the app reports its health (sectors, channels OK, last push received) so the admin can see who is actually reachable before the gincana. Needs a small write endpoint (e.g. Firestore with security rules); not in v1.

#### Other v1 features

- Inbox: the last N notifications stored on the device; tapping one opens the task link.
- **Self-update**: no Play Store, so the app checks a `version.json` in the GCS bucket on launch and offers to download the new APK.

#### Platform constraints

- **Android developer verification (Brazil)**: since 30 Sep 2026, certified Android devices in Brazil require apps to come from a verified developer, including sideloaded APKs. Options: (a) Google's free *limited distribution* account for students and hobbyists, capped at a small number of devices (reported as 20, possibly raised to 50); (b) full verification (identity check + one-time fee), no device cap; (c) users install unverified APKs through the "advanced flow" (24-hour wait) or ADB, which isn't realistic for a whole team. For a full team, **(b) is probably required**. Check current terms before building, and register the package name and signing key early.
- `minSdk`: as low as FCM and channels allow (Android 8 / API 26 for channels; decide after looking at the team's oldest phones).
- Full-screen intents (alarm-clock-style takeover) need a user grant on Android 14+ for non-alarm apps; optional, not in v1.

### 5.5 Relay (LAN)

A second small Go binary on the Pi (or laptop), alongside Vikunja. All connections outbound, except Vikunja's webhooks to `localhost`.

Loops, each independent and with timeouts:

- **Feed → Vikunja.** Every ~15s, list `events/` after its cursor (read-only GCS credentials). For each event, create or update the Vikunja task. Mapping (task ID ↔ Vikunja task ID) and cursor live in the relay's own SQLite. Idempotent: replaying an event is harmless.
- **Vikunja → Telegram + app.** Receive Vikunja webhooks (`task.updated`, `task.overdue`, …) and post status changes to the sector chats and FCM topics ("Tarefa 42 → Pronta para entrega"). Has its own small outbox.
- **Backups.** Every N minutes, copy Vikunja's SQLite (via its online backup API, not a raw file copy) and files to `backups/` in GCS. Keep the last K.
- **Heartbeat** to its own dead-man check, so a dead Pi is noticed too.

If the relay restarts, it resumes from its cursor. If its SQLite is lost, it rebuilds the mapping by matching Vikunja tasks on the task ID stored in each card.

### 5.6 Vikunja (LAN)

- Vikunja ≥ 2.x, arm64 binary, SQLite, files on local disk (backed up by the relay).
- **Individual accounts** for fechamento (small group; gives assignees and history). One bot user + API token for the relay.
- `bootstrap` command (relay CLI) creates, idempotently from config:
  - one project per gincana;
  - kanban view with buckets = statuses from the 2015 sheet: Pendente, Em andamento, Em busca de item, Pronta para entrega, Entregue (done bucket), Não pontuada;
  - colored labels per sector and per batch;
  - saved filters per batch ("Entrega de Lote") and per sector;
  - list/table views sorted by due date ("próximas tarefas").
- Each task the relay creates gets:
  - title `NNN - Título`;
  - description: parsed fields, link, organizer revision history;
  - due date = delivery deadline; **reminder = deadline − internal margin** (20 min in 2015, from config);
  - labels: sector, batch;
  - attachment: PDF snapshot.
- Fechamento owns status (bucket), assignees, comments. The relay never overwrites those; on revisions it updates description, due date, labels, attachments and adds a comment noting what changed.

### 5.7 Archive

`archive/<gincana>/<task number>/<revision hash>/` with `page.html`, `task.pdf`, `parsed.json`. Written by the poller, never modified. This is the backup of record; Vikunja is a view on top of it.

## 6. Reliability rules

1. **Discovery is never blocked** by fetching, parsing, Chrome, Telegram or Vikunja. Recording "task N exists" happens before any of those.
2. **Every external call has a timeout.** No `http.DefaultClient`, no `Must*`.
3. **No panics cross a task boundary.** Each task's processing recovers and records the error on that task.
4. **Degrade, don't go quiet.** A parse failure still notifies with the link. A PDF failure still delivers. A Vikunja outage still delivers to Telegram.
5. **Restart is always safe.** All state is persisted; all deliveries are idempotent or at-least-once with dedup by external ID.
6. **Bounded retries with backoff**, then an admin alert. Never a tight retry loop.
7. **Config errors fail at deploy**, not mid-event.
8. **Manual way in.** `/tarefa <link>` in the admin chat injects a task into the same pipeline. If Blackout changes their site mid-event, people keep working while the parser gets fixed.
9. **No secrets in the repo.** Telegram token, Vikunja token, FCM/GCS credentials and the APK signing key come from Secret Manager (cloud) or an env file outside git (LAN).

## 7. Monitoring and alerts

| Check | Mechanism | Alerts when |
| --- | --- | --- |
| Poller alive | Dead-man service (e.g. healthchecks.io) with the cron schedule | No ping within the expected window |
| Poller healthy | Run reports failure to the dead-man service + admin chat | Scrape errors, lock stuck, state save failed |
| Suspicious scrape | Compare with previous run | Task count drops sharply or goes to zero; unmapped category seen |
| Parse quality | Per task | `partial` / `failed` parse |
| Delivery stuck | Outbox | A delivery exceeds max attempts |
| Relay / Pi alive | Separate dead-man check | No ping |
| FCM delivery | FCM send errors per topic | Send failures (Telegram still delivers) |

The dead-man service is outside GCP on purpose: a monitor cannot run on the thing it monitors.

## 8. Configuration

One YAML file per gincana, committed (no secrets in it).

```yaml
gincana:
  id: liberato-2027
  name: "Blackout - Liberato 2027"
  timezone: America/Sao_Paulo
  window: { start: 2027-04-10T07:00, end: 2027-04-12T23:00 }

source:
  kind: blackout
  gincana_hash: "<g= value from the site>"
  categories:            # organizer category → our sector
    d81abdbc46a5f2c4484509cc1e92890d: artistica   # Artísticas
    f61bf06e01216518319062191ad95211: artistica   # Confecção
    c50ac453d1925717378613d277d83d49: midias
    80d96e358cca5664e005f3614c693558: charadas    # Lógicas
    7c5457dac4ef829a56fcb1280cee2948: diversas    # Surpresa
    7f4a15d9285ccbdc51baa8db839db330: diversas
    928705d9fbcfa45c04ba468ff7d1da50: esportiva
    2e3280240557b6ed8e25072e8db81d13: rua
    # 0094e9a3… Caças (Objetos), 93d99da7… Relíquias: unmapped in 2025, decide

schedule:
  main: "1-59/5 * * * *"
  burst: [0s, 40s, 80s]
  safety_net: "3-59/5 * * * *"

sectors:
  artistica: { name: "Artística", color: "e8590c", chats: { all: -100…, batch: -100…, no_batch: -100… } }
  # …
  default: diversas      # where unmapped tasks go

deadlines:
  internal_margin: 20m

statuses: [Pendente, Em andamento, Em busca de item, Pronta para entrega, Entregue, Não pontuada]

telegram:
  admin_chat: -100…
```

CLI (same binary, subcommands):

- `poller run` — one scheduled execution.
- `poller check` — validate config, reach every chat with a test message, scrape the live site once without delivering, report discovery and parse results. Run the night before.
- `poller replay <fixture>` — run the pipeline against saved HTML (tests, debugging).
- `relay run`, `relay bootstrap`, `relay restore <backup>`.

## 9. Deployment

### Cloud (GCP)

Chosen on cost (scale-to-zero jobs, no database instance). Per-run resources: 1 vCPU, ~1 GiB (Chrome).

- Artifact Registry (image), Cloud Run Job, two Cloud Scheduler jobs, one GCS bucket, Secret Manager, a service account for the job and a read/write-limited one for the relay.
- Infra as code (Terraform or a single script): `up` a week before, `down` after exporting the archive. Scheduler enable/disable tied to the gincana window.
- Cost: expected to be within or near free tiers for a few event days. **To verify before committing**: current Cloud Run Jobs, Cloud Scheduler (job count) and GCS free-tier terms, and region (free GCS storage is limited to some US regions; latency to Blackout does not matter for a 5-minute cadence).

### LAN

- Raspberry Pi Zero 2W is the minimum target; Pi 4/5 or any Linux laptop works the same.
- Plain binaries + systemd units (no Docker on a 512 MB board). `Restart=always`, watchdog.
- Fixed LAN address or mDNS name for fechamento's browsers. No HTTPS on LAN means no PWA install; browser use is fine.
- Pi caveats to handle: measure Vikunja + relay memory on the real board; good SD card; power bank / UPS HAT (also covers HQ power cuts); USB ethernet adapter if venue Wi-Fi is bad.
- **Fallback:** any laptop runs `relay restore <latest backup>` and takes over in minutes.

## 10. Repository layout

Greenfield, on the orphan branch `main` of the same repository. The 2025 code stays on `master` (tag it `v2025`).

```
cmd/poller/         main for the cloud job
cmd/relay/          main for the LAN relay
android/            Kotlin app (Gradle project)
internal/source/    Source interface; blackout/ implementation + fixtures
internal/parse/     HTML / PDF / OCR helpers
internal/store/     SQLite schema, migrations, outbox
internal/telegram/
internal/fcm/
internal/vikunja/   API client (bot token)
internal/gcs/       state lock/load/save, events feed, archive
config/             one YAML per gincana
deploy/             infra as code, systemd units
docs/
testdata/           HTML fixtures, Wayback capture list, 2024 printouts
```

Not carried over from `master`: `server/`, `web/`, `proto/`, `gen/`, `buf*.yaml`, `package*.json`, committed `node_modules/` (79 MB), `sniffer/vendor/`, `docker-compose.yaml` (empty), and the old `docs/*.md`. Carried over as data: the Blackout fixtures, the 2024 printouts, the Wayback capture list; Blackout category IDs and chat routing go into config (§8).

## 11. Open questions

1. **Blackout's task format this year**: inline HTML only (as in 2024 and 2025), or also PDFs/images? Decides whether PDF/OCR is ever needed. (The old `sample_data/*.pdf` turned out to be browser printouts of Blackout's 2024 HTML pages.)
2. **Unmapped categories**: Caças (Objetos) and Relíquias were not routed in 2025. Which sector, or their own?
3. **Score tracking (the 2015 Pontuação tab)**: Vikunja has no numeric "points obtained" field. Options: a label per score, a comment convention, or a small summary the relay computes (`/placar`). Phase 4.
4. **State store**: SQLite-in-GCS (proposed) vs Firestore. Revisit after phase 2.
5. **Gincana dates and hours**, to set the scheduler window.
6. **Who needs status-change messages**: every sector chat, or only the sector's "all" chat?
7. **Android developer verification**: limited-distribution account (device cap) vs full verification (ID + fee). How many Android users on the team?
8. **Oldest Android version** in use on the team, to set `minSdk`.
9. **Board vs app first** in phase 3 (they are independent).

## 12. Phases

**Phase 0: housekeeping** (before any code)
- Revoke the old Telegram bot token (BotFather) and change the Vikunja password; both are in git history.
- Remove or privatize the README link to the 2015 sheet, and delete its hidden personal-data tab.
- Tag `master` as `v2025`; make `main` the default branch once it has code.

**Phase 1: poller core, local**
- Blackout source + HTML parser with fixture tests (including the 2025 bugs as regression tests).
- SQLite store + outbox; Telegram delivery; local file state; `check` and `replay` commands.
- Runs on a laptop with cron. This alone already beats 2025.

**Phase 2: cloud**
- GCS state/lock/feed/archive; Cloud Run Job + Scheduler; Secret Manager; dead-man heartbeat; admin alerts; infra script with `up`/`down`.

**Phase 3 (two independent tracks, either order)**
- 3a, fechamento board: relay (feed → Vikunja, backups, heartbeat); `bootstrap`; measured on a Pi Zero 2W.
- 3b, Android app: FCM sending in the poller; app with topics, channels, onboarding/health screen, test push, inbox, self-update; developer verification sorted before distributing.

**Phase 4: extras**
- Vikunja webhooks → Telegram/app status updates; app health reporting; deadline/batch reminders ("Lote 2 fecha em 30min, 3 tarefas não estão prontas"); `/placar`; PDF/OCR path if needed; optional LLM summaries.

**Before each gincana:** `up`, `poller check`, `relay bootstrap`, everyone installs/updates the APK and gets all-green on the health screen, a rehearsal against Wayback captures, then enable the scheduler window.
