# auto-task-sheet v2: design

Status: draft, implementation started (revised 2026-12-12). Replaces the 2025 sniffer, the 2025 Vikunja setup, and the unbuilt gRPC API server and web UI.

## 1. Context: how a gincana is organized

| Term | Meaning |
| --- | --- |
| **Organizadora** | The organizer (Blackout so far, not confirmed for 2027). Source of all tasks. |
| **Equipe** | A competing team. A gincana has N equipes; this tool serves **one** equipe (ours). |
| **Setor / Comissão** | A part of the equipe that handles certain kinds of tasks: **Artística, Charada, Diversas, Esportiva, Rua**. |
| **Categoria** | The organizer's classification of a task (Artísticas, Confecção, Mídia, Lógicas, Caças (Objetos), Relíquias, …). Each categoria is handled by one setor, configured per gincana. |
| **Subsetor** | Optional split inside a setor, varying by equipe. Typical: Artística → **Dança**, **Construção** (figurines, sculptures, objects), **Mídias** (video recording and editing); Diversas → **Documentos** (IDs, driver's licenses, utility bills, car registrations, …), **Objetos**; Rua → **Massa**, **Pontos**, **Mesa**. |
| **Líder de Setor** | 1–3 per setor. Organizes the setor and communicates with Fechamento. |
| **Fechamento de Setor** | 0–3 per setor, depending on how it's organized. Sub-leaders, e.g. going after objects needed for delivery. |
| **Fechamento** | The central sector: logistics, delivery and coordination. |
| **Líder Geral** | 4 per equipe. **Required to deliver** any Fora de Lote task and the Lote as a whole. A resource that Fechamento allocates. |
| **Líder de Rua** | 1–2 per equipe. May replace a Líder Geral when delivering a **Fora de Lote Rua** task. |
| **Lote** | A batch: tasks delivered together by Fechamento at a time and place set in advance by the organizadora. |
| **Fora de Lote** | Tasks delivered individually, on the spot, at any time and place within the task's window. |
| **Embalar** | Packing a Lote task: everything for that task goes into its own box or envelope, containing only that task's delivery. |
| **Ficha de Lote** | Hand-written form listing exactly what is delivered for each task in a lote. Two copies, signed by the equipe and the organizadora. Must match the delivery. The exact rules depend on the organizadora; a strict one: "escrito à mão, à caneta, sem rasura, sem linha em branco, com as entregas em ordem de numeração de tarefa, duas vias". Lote deliveries generally **don't allow electronic devices** (phones, watches, …). |
| **Massa** (Rua) | People who scavenge the playing area for tiny things (buttons, stickers, resistors, …), avoiding the organizadora's **Vilões**. |
| **Pontos** (Rua) | People stationed in specific sections of the playing area as overwatch. |
| **Mesa** (Rua) | Rua's HQ: coordinates deliveries to Fechamento, directs the Massa to locations, communicates with the Pontos. |
| **Mapeamento** (Rua) | Before the gincana, Rua photographs the playing area and uploads the photos to shared storage (e.g. a Google Drive folder), tagged with identifiable characteristics. Used to locate the organizadora's heavily post-processed pictures of places. Out of scope for now (§2). |
| **Aviso** | A notice Fechamento sends centrally to the tool's users: everyone, setores, roles or people. |

**Users of the tool:** Líderes de Setor, Fechamentos de Setor, Rua's Mesa, Líderes Gerais, Líderes de Rua and Fechamento (plus an admin). Common team members don't use it. Expect up to ~30 people.

## 2. Goal

- Every new task, and every revision of a task, reaches **its setor's leaders and Fechamento** within a couple of minutes of posting, on their phones: a sideloaded Android app (loud, preconfigured notifications) plus Telegram (iOS, and fallback).
- Setores report progress, delivery and scores themselves; **Fechamento confirms** outcomes and is notified of every change.
- Fechamento **allocates Líderes Gerais / de Rua** to deliveries, and they get their assignments on their phones.
- Fechamento can send **avisos** centrally to everyone, to setores or to roles, and see who acknowledged them.
- Fechamento has one web panel with everything: a visual kanban board, deliveries, lotes, avisos and a correct **placar** per setor, per lote and overall.
- An **archive** (raw page, PDF snapshot, parsed data) survives anything else going wrong.

### Priorities

1. **Uptime.** In 2025 the scraper broke mid-gincana and Vikunja had uptime problems. Missing tasks during the event is the failure that matters.
2. **Simplicity of operation.** No servers to babysit, no IPs to update, no manual steps mid-event.
3. Performance does not matter beyond "within a couple of minutes".

### Non-goals

- Anything for common team members.
- Serving more than one equipe (no multi-tenant isolation).
- A general-purpose task manager. The panel only does what a gincana needs.
- Live location tracking of Líderes Gerais. Places are free text (or a maps link).
- Mapeamento tooling (Rua's photo library and matching). Possible later; the archive keeps task images so it stays an option.
- LLM-based extraction. Parsing is deterministic; an LLM may later add summaries, never on the critical path.
- An iOS app. iOS users stay on Telegram.

## 3. What went wrong in 2025

Reading the old `sniffer/` code (branch `master`), the process could die or freeze silently:

| Cause | Where |
| --- | --- |
| Panics with no recovery: `rod.Must*`, nil `res` in `getJWTAuth`, nil `Receivers` entry, `idMatcher…[0][1]` | `internal/blackout/task.go`, `pkg/vikunja/task_poster.go`, `pkg/telegram/messenger.go`, `internal/blackout/task_list.go` |
| No timeouts on HTTP or Chrome; one hung request froze the loop | `http.DefaultClient`, rod page loads |
| Unbuffered channels; a stuck Telegram or Vikunja call blocked everything behind it | `pkg/watcher/notify.go` |
| Retries every 5s forever on a failing send | watcher + telegram |
| Config mismatches only discovered at runtime (`"Esportivas"` vs `"Esportiva"`; lote parsed as `"Lote 1"` instead of `"1"`) | `receivers.json`, `GetBatch` |
| Self-hosted Vikunja on a VM whose IP changed, hardcoded in source | `vikunja_host` |
| Nobody noticed: a dead or frozen process looked exactly like "no new tasks" | — |

Every rule in §8 exists because of a row in this table.

## 4. Roles and permissions

People are registered by **invite code** from the admin (`ats invite --role lider_setor --setor artistica`). Redeeming it in the app, or with `/start <code>` to the Telegram bot, links that phone or Telegram account to the person and role. One person can hold several roles. Every app request and Telegram button press is checked against these roles.

| Role | Receives | Can do | Main interface |
| --- | --- | --- | --- |
| **Líder de Setor** | New tasks and revisions for their setor; outcomes of their reports; delivery assignments for their setor's tasks | Set working statuses; hand Lote tasks to Fechamento with their conteúdo; **report** Fora de Lote outcomes and scores; **request a delivery** (Líder Geral); assign tasks to subsetores | App or Telegram |
| **Fechamento de Setor** | Same tasks as their setor's leaders (or only their subsetor's, if they belong to one) | **Same as Líder de Setor** | App or Telegram |
| **Mesa** (Rua) | Rua's tasks; delivery assignments for Rua tasks | Rua's operational HQ: by default the same permissions as a Líder de Setor, scoped to Rua (working statuses, conteúdo, reports, delivery requests) | App or Telegram |
| **Líder Geral** | **Their delivery assignments** (task, place, time); Lote deliveries | Accept an assignment; mark "a caminho" / "entregue"; **report** outcomes and scores (Fora de Lote and Lote); set own availability; **enter lote times and places** (announced to them in person) | App or Telegram |
| **Líder de Rua** | Same as Líder Geral, only for Fora de Lote **Rua** tasks | Same as Líder Geral, for those tasks | App or Telegram |
| **Fechamento** | **Everything**: all tasks, all status changes and reports, delivery requests, reminders, placar | Everything: confirm or reject reports; **assign Líderes Gerais / de Rua** (always Fechamento's call); manage lotes, packing and the Ficha de Lote; **send avisos**; remap categorias and move tasks between setores; set any status | Web panel, plus app or Telegram on the go |
| **Admin** | Operational alerts | Invites, roles, manual task injection | Admin Telegram chat, CLI |

These defaults are configurable per gincana (§10).

## 5. Domain model

### 5.1 Categorias → setores

- A task keeps its organizer **categoria** (shown everywhere, used in the placar).
- Each categoria maps to one **setor**. The config sets the initial mapping; several categorias can map to one setor (Artísticas, Confecção and Mídia → Artística). Categorias with no obvious home keep their categoria and go wherever that year's equipe decides (Caças (Objetos) and Relíquias → Rua by default).
- **Changeable on the spot** by Fechamento (app or Telegram), during the gincana:
  - remap a categoria to another setor: applies to new tasks, and Fechamento chooses whether to move that categoria's open tasks too;
  - move a single task to another setor.
  Both notify the old and new setor and Fechamento, and are recorded in the task's history. The database holds the live mapping; the config only seeds it.
- A categoria seen on the site but missing from the config goes to a fallback setor **and** raises an admin alert.
- **Subsetores** are optional and configured per setor. A categoria can default to a subsetor (Mídia → Artística/Mídias, Confecção → Artística/Construção); otherwise a Líder de Setor assigns the task to a subsetor. Fechamentos de Setor tied to a subsetor get that subsetor's tasks; leaders get the whole setor.

### 5.2 Lote and Fora de Lote

| | Lote | Fora de Lote |
| --- | --- | --- |
| Delivered by | **Fechamento**, in bulk, with one Líder Geral, at a time and place set by the organizadora (announced to the Líderes Gerais right before the gincana), together with the signed **Ficha de Lote** | **The setor**, with a **Líder Geral** (or a **Líder de Rua** for Rua tasks), on the spot, any time/place within the task's window |
| Score known | At or after the lote's delivery, for all its tasks at once | Usually on the spot (almost all Esportiva, most Artística); later for judged work (videos/Mídia, sculptures/Construção) |
| Score recorded by | Fechamento | Líder Geral or Líder de Setor reports, Fechamento confirms |

Detected from the task (Blackout: "Lote N" in the delivery info; none = Fora de Lote); Fechamento can override.

A **Lote** is its own entity: number, delivery time, place, state (`aberto` → `entregue` → `com resultado`), and the **one Líder Geral** assigned to deliver it. Times and places are **announced in person to the Líderes Gerais immediately before the gincana**, so a Líder Geral or Fechamento enters them at the start (app or `/lote`); nothing to scrape or configure in advance. Until a lote has a time, its tasks get no deadline reminders and Fechamento is reminded to fill it in.

### 5.3 Entregas (deliveries) and Líderes Gerais

Líderes Gerais are scarce (4, plus 1–2 Líderes de Rua) and every Fora de Lote delivery needs one, so deliveries are tracked explicitly:

| State | Meaning | Set by |
| --- | --- | --- |
| Solicitada | Setor asked for a delivery: task, place, earliest time, notes | Setor (Líder de Setor, Fechamento de Setor, Mesa) or Fechamento |
| Atribuída | Fechamento assigned a Líder Geral (or Líder de Rua, if the task is Rua). Always Fechamento; líderes don't claim requests themselves | Fechamento |
| Aceita | The líder acknowledged it | Líder Geral / de Rua |
| A caminho | On the way | Líder Geral / de Rua |
| Realizada | Delivered to the organizadora; score reported if known | Líder Geral / de Rua (or Líder de Setor) |
| Cancelada | No longer needed | Setor or Fechamento |

- Each Líder Geral / de Rua has an **availability**: livre, em entrega (derived from their active deliveries), indisponível (set by them or Fechamento).
- Assigning shows who is free, who is busy until when, and **warns about conflicts** (the same líder on overlapping deliveries) and about rule violations (a Líder de Rua on a non-Rua task).
- An unassigned request that gets close to the task's deadline escalates to Fechamento.
- A Lote delivery is a delivery too: one per lote, with its Líder(es) Geral(is).

### 5.4 Lote packing and the Ficha de Lote

A lote delivery is only accepted if the Ficha de Lote matches what is in the boxes, so the tool tracks each Lote task through packing:

| Field (per Lote task) | Set by | Meaning |
| --- | --- | --- |
| **Conteúdo** | Setor, when handing the task to Fechamento (Entregue à Fechamento) | Exactly what is being delivered, in the words that will go on the ficha ("1 vídeo em pendrive, 3 min"; "RG original de pessoa nascida em NH") |
| **Embalada** | Fechamento | Packed in its own box/envelope, labeled with the task number |
| **Conferida** | Fechamento | Box checked against the conteúdo |

From these, the tool provides:

- A **lote checklist** for Fechamento: every task in the lote with status, conteúdo, embalada, conferida; anything missing highlighted. Reminders escalate as the lote time approaches.
- A **Ficha de Lote draft**, built digitally and **printed**: lote number and, per task in number order, number, title and conteúdo, with no gaps. Each lote has a **responsável pela ficha** (a specific Fechamento member, assigned with the lote) who transcribes it by hand. The layout follows a per-organizadora **template** (field order, sorting, header), since the required format varies. (2015's "Entrega de Lote" tab did the same job.)
- **Ficha state** per lote: `rascunho` → `transcrita` (marked by the responsável) → `assinada`. Strict rules (pen, no erasures, no blank lines) mean a late change is a rewrite, so once the ficha is `transcrita`, **any change** to that lote's tasks or conteúdo alerts the responsável and Fechamento: "Ficha do Lote 2 precisa ser refeita: tarefa 41 mudou".
- After delivery, a **photo of the signed ficha** (uploaded from the app or sent to the bot) is attached to the lote, as the record for any later dispute about scores.

Changing a task's conteúdo after it's conferida un-confers it.

**No devices at the delivery.** Lote deliveries generally forbid phones and watches, so:
- everything the delivery needs is on paper (the ficha, plus a printed checklist of boxes in number order);
- the assigned Líder Geral is automatically **indisponível** for the lote's window and gets no assignments during it;
- the delivery is marked done, and the ficha photo uploaded, after they come back.

### 5.5 Status

One status list, configurable per gincana. "Setor" below means Líderes de Setor, Fechamentos de Setor and, for Rua, Mesa (they all have the same permissions).

| Status | Applies to | Meaning | Set by |
| --- | --- | --- | --- |
| Pendente | Both | Posted, nobody on it yet | System |
| Em andamento | Both | Being worked on | Setor, direct |
| Em busca de item | Both | Waiting on an item | Setor, direct |
| Entregue à Fechamento | Lote | Handed to Fechamento, with its conteúdo filled in | Setor; **Fechamento confirms receipt** |
| Entregue | Both | Delivered to the organizadora, score not known yet | Fora: Setor or Líder Geral. Lote: Fechamento or Líder Geral (marking the lote delivered) |
| Pontuada (N pts) | Both | Scored | Same as Entregue |
| Não pontuada | Both | Delivered, scored zero / rejected | Same as Entregue |
| Não entregue | Both | Missed the window or abandoned | Fechamento |

**Rule:** working statuses (Em andamento, Em busca de item) are applied directly. Everything else set by someone outside Fechamento is a **report**, applied once Fechamento confirms; what Fechamento sets itself is final. Every change notifies Fechamento.

Fora de Lote tasks have no hand-off to Fechamento: requesting a delivery (§5.3) is how a setor says the task is ready.

A report is stored as a **pending report** next to the confirmed status. The task shows "Pontuada 350 (aguardando confirmação)" until Fechamento confirms or rejects (the reporter is told why).

### 5.6 Scores and placar

- Each task has max points (parsed) and obtained points (confirmed).
- The placar is computed from the database: total, per setor, per categoria, per lote, plus "pending" (delivered, not yet scored), like the 2015 Pontuação tab.
- Shown as: a Placar page in the web panel (live); `/placar` in Telegram; a placar screen in the app.

### 5.7 Deadlines and reminders

- Due date = the task's delivery deadline (Fora) or its lote's time (Lote).
- **Internal deadline = due − internal margin** (20 min in 2015's "Tarefas Sub 20min" tab; configurable).
- At the internal deadline: remind the setor and Fechamento if the task isn't Entregue à Fechamento (Lote) or delivered / requested (Fora) yet, and Fechamento if a requested delivery still has no Líder Geral.
- Lote reminders to Fechamento, the setores involved and the assigned Líder Geral: "Lote 2 fecha em 30 min: 3 tarefas não foram entregues à Fechamento, 2 não embaladas".

### 5.8 Avisos

Fechamento (and the admin) can send notices centrally instead of someone typing into a Telegram group:

- **Targets:** everyone using the tool; one or more setores; roles (e.g. all Líderes Gerais, all Fechamentos de Setor); specific people. Tool users only, never the equipe's general groups.
- **Urgency:** normal, or **urgente** (alarm-style channel in the app, pinned in Telegram).
- **Ciente:** each aviso has an acknowledge button (app and Telegram). Fechamento sees who has and hasn't acknowledged, and can re-notify the ones who haven't.
- Sent from the app, from Telegram (`/aviso`, then pick targets with buttons), or the CLI. Stored with sender, targets and acknowledgments.

## 6. Architecture

```
┌──────────────────────────── GCP (cloud) ────────────────────────────┐
│                                                                     │
│  Cloud Scheduler                                                    │
│   1-59/5, 3-59/5 ──► Cloud Run Job "ats poll" ──► organizadora site │
│   * * * * *  ──────► ats serve /tick (reminders, escalations,       │
│                                       outbox retries)               │
│                                                                     │
│  Cloud Run service "ats serve"                                      │
│   ◄── browsers: web panel (Fechamento, leaders, iOS users)          │
│   ◄── Telegram webhook (commands, inline buttons)                   │
│   ◄── Android app (JSON API)                                        │
│   ──► Telegram, FCM                                                 │
│                                                                     │
│  Cloud SQL Postgres ◄── poll, serve                                 │
│  Cloud Storage: archive/, backups/, apk/                            │
└─────────────────────────────────────────────────────────────────────┘
```

One Go binary, `ats`, with subcommands: `ats poll` (the scheduled job), `ats serve` (web panel, JSON API, Telegram webhook, tick), plus admin commands. One build, one image. No self-hosted machines.

Consequences:

- Everything is reachable from anywhere: HQ's network, mobile data, any phone. HQ losing power or internet only affects the people at HQ, who can switch to mobile data.
- If the poller fails, the heartbeat stops and the admin is alerted (§9).
- The database is the single source of truth. The panel, Telegram and the app are views and inputs over the same rules.
- During the event `ats serve` keeps one instance always running (no cold starts, live updates stay connected); outside it, it scales to zero.

## 7. Components

### 7.1 Database (Cloud SQL Postgres)

A proper, network-reachable database: every component reads and writes it, and you can inspect it with any Postgres client.

Main tables: `gincana`, `setor`, `subsetor`, `categoria_map`, `person`, `person_role`, `device`, `invite`, `lote` (incl. responsável, ficha state and photo), `task` (incl. subsetor, conteúdo, embalada, conferida), `task_revision`, `status_change` (history with kind = direct / report / confirmation / rejection, and who), `score`, `entrega`, `lider_availability`, `outbox` (pending deliveries with attempts, backoff and external IDs), `event` (monotonic feed for the relay), `scrape_run` (discovery stats, delays, errors); `aviso`, `aviso_target`, `aviso_ack`.

- Migrations versioned in the repo, applied by `ats migrate` at deploy.
- Connections through the Cloud SQL connector (IAM auth, no public IP allow-list).
- Backups: Cloud SQL automated backups plus a nightly `pg_dump` to Cloud Storage.
- **Why Cloud SQL:** same provider and region as Cloud Run, reachable from it through the built-in connector, managed backups, and no cold starts on the day (serverless Postgres free tiers suspend when idle and give no uptime commitment).
- **Cost control:** the instance only exists for the season. Smallest shared-core instance while preparing; stopped (storage only) when not in use; `down` deletes it after the export. A month of the smallest instance should cost a few dollars (to verify against current pricing).
- **Uptime on the day:** shared-core instances aren't covered by Cloud SQL's SLA, so for the gincana weekend `up --event` resizes to the smallest dedicated-core instance (a restart, done the day before) and sets a **deny-maintenance period** over the event so Google doesn't schedule maintenance then. High availability (a standby replica) is not worth the cost for one day; a restore from backup is the fallback.

### 7.2 Poller (`ats poll`, Cloud Run Job)

Each execution is short-lived: scrape, record, enqueue, exit. A frozen process is impossible by construction; a stuck run hits the job timeout and is killed, and the next one starts clean.

#### Schedule

Blackout posts on 5-minute marks (HH:00, :05, :10, …).

- **Main run:** `1-59/5 * * * *` → :01, :06, :11, …
- **Burst inside each main run:** scrape at roughly +0s, +40s, +80s, then exit.
- **Safety net:** `3-59/5 * * * *` for off-cadence posts (corrections, re-posts).
- Enabled only during the gincana window. All of the above in config.
- Every discovered task logs **discovery delay** = discovered_at − posted_at, to tune the offset.

#### Pipeline per run

1. **Lock.** Postgres advisory lock; if another run holds it, exit.
2. **Discover** via the organizadora's `Source` (§7.3): list tasks per configured categoria, plus a cross-check listing to catch unmapped categorias.
3. **Diff.** New organizer ID for a known task number = new revision. Unknown number = new task. Record immediately (rule 1, §8).
4. **Fetch + archive** each new task/revision with its own timeout: raw page and its embedded images, plus a PDF snapshot via headless Chrome (best-effort, retried next run on failure).
5. **Parse** (§7.3): `ok`, `partial` or `failed`.
6. **Enqueue** notifications for the setor's leaders and Fechamento.
7. **Deliver**: drain the outbox (also drained by `/tick` every minute). A revision **replies to** the original Telegram message.
8. **Heartbeat** to the dead-man service with success or failure.

Delivery is at-least-once: a crash between "Telegram accepted" and "marked sent" can duplicate one message. Acceptable; losing one is not.

### 7.3 Sources and parsing

The organizadora isn't confirmed for 2027, so the organizer-specific part sits behind one interface:

```go
type Source interface {
    List(ctx) ([]Listing, error)              // number, title, categoria, organizer ID, link, posted at
    Fetch(ctx, Listing) (Raw, error)          // raw bytes + content type (HTML, PDF, image)
    Parse(ctx, Raw) (ParsedTask, ParseStatus) // deterministic, template-specific
}
```

**Designed for HTML, PDF and images; only HTML is implemented** until we know the 2027 organizadora and format. Strategies, in order:

1. **HTML** (Blackout): task page `div.rodape` → table. Row 2 = delivery info (lote, deadlines), row 3 = scoring.
2. **PDF text layer** (later).
3. **OCR on cropped template regions** (later).

Parsed fields: number, title, categoria, lote (number or none), delivery start/end, max points / scoring text, link, posted at.

Rules:

- Required: number, title, link, categoria. Anything else missing → `partial`, never blocks delivery.
- Lote regex captures the **number** (`Lote (\d+)` → group 1), with a regression test.
- Tested against `testdata/blackout/` (HTML fixtures, Wayback captures). The 2024 PDFs there are browser printouts of Blackout's HTML pages, layout reference only.
- Blackout specifics: the task list's categoria column is an icon, so the source lists **per categoria** (11 small requests) and cross-checks with `todos`.

### 7.4 Server (`ats serve`, Cloud Run service)

- **Web panel** (§7.8), server-rendered.
- **Telegram webhook:** commands (`/start <invite>`, `/placar`, `/lote`, `/livre` / `/indisponivel` for líderes gerais, `/aviso`, `/tarefa <link>` for manual injection, `/status`) and inline-button callbacks (status, reports, delivery requests, assignments, confirmations).
- **JSON API for the Android app:** redeem invite, register FCM token, tasks for my setor, status changes and reports, delivery requests, my assignments, availability, Fechamento's confirm/reject, assign and avisos, acknowledgments, placar, test push, device health.
- **`/tick`** (Cloud Scheduler, every minute): reminders, escalations, outbox retries.
- Auth: Telegram webhook secret header; the app uses per-device bearer tokens issued at invite redemption; the web panel uses a session cookie, logged in via a one-time link sent by the bot or the app (no passwords). Tokens stored hashed.
- All writes go through one domain layer that enforces §4 and §5, whatever the channel.

### 7.5 Main flows

**New task.** Poller records it → Líderes de Setor and Fechamentos de Setor of its setor, and Fechamento, get it (app "Novas tarefas" channel / setor Telegram chat) → the card appears live on the panel.

**Working on it.** The setor moves it through Em andamento / Em busca de item from the panel, the app or Telegram buttons → Fechamento is notified → the card moves on everyone's board.

**Fora de Lote delivery.**
1. The setor (Líder de Setor, Fechamento de Setor or Mesa) requests a delivery (place, earliest time, notes).
2. Fechamento gets the request with the list of free Líderes Gerais (and Líderes de Rua for Rua tasks) and assigns one, in the app or Telegram.
3. The assigned líder gets a loud notification (task, place, time, link), accepts, marks "a caminho", then "realizada" and reports the score if known.
4. The task becomes Entregue (and Pontuada / Não pontuada if a score was reported), pending Fechamento's confirmation.
5. Fechamento confirms with a button (panel, app or Telegram). The setor and the líder are notified; the placar updates.

**Score known later** (judged work): the setor reports it when it comes out; Fechamento confirms.

**Lote.**
1. At the start of the gincana, a Líder Geral or Fechamento enters each lote's time and place, as announced in person; Fechamento assigns one Líder Geral and one responsável pela ficha per lote.
2. Setores hand tasks to Fechamento and mark them Entregue à Fechamento, with their conteúdo; Fechamento confirms receipt.
3. Fechamento packs and checks each task (embalada, conferida) against the lote checklist; reminders escalate as the lote time approaches.
4. The responsável prints the Ficha de Lote draft and transcribes it by hand (two copies), then marks it `transcrita`. Later changes to the lote raise an alert.
5. Delivery, without devices. Afterwards, Fechamento (or the Líder Geral, confirmed by Fechamento) marks the lote delivered: packed and checked tasks become Entregue, the rest Não entregue. The photo of the signed ficha is attached.
6. When results come out, Fechamento records scores per task (panel, app or Telegram).

### 7.6 Telegram

Channel for iOS users and fallback for everyone.

- One bot, webhook mode (to the api). Token in Secret Manager.
- Messages in Portuguese, one template per kind (new task, revision, parse failure "falha ao ler detalhes, abra o link", status change, report, confirmation/rejection, delivery request, assignment, reminder, aviso, ficha alert, placar).
- **Group chats:** one per setor (its Líderes de Setor, Fechamentos de Setor and, for Rua, Mesa; no subsetor chats), one for Fechamento, one for Líderes Gerais / de Rua, and one admin chat.
- **Direct messages** from the bot for anything personal: your assignment, the outcome of your report. Possible because everyone `/start`s the bot during onboarding.
- Inline buttons; presses are only accepted from people whose role allows that action.
- Routing by **setor ID** from config, validated at deploy (`ats check`): every categoria maps to a setor, every setor has a chat, every chat is reachable.
- Rate limits (~20 msgs/min per group) handled by the outbox deferring.

### 7.7 Android app

Native Kotlin, `minSdk` 28 (Android 9), distributed as a signed `.apk`.

#### Push: Firebase Cloud Messaging

- Works for sideloaded apps on phones with Google Play Services; phones without them use Telegram.
- Free; sent by the poller and api with the HTTP v1 API using the GCP service account.
- Topics per setor, per role (`fechamento`, `lideres-gerais`, `mesa`, …), `todos`, `admin`; personal messages (assignments, report outcomes) to the device token.
- High-priority **data** messages; the app picks channel, sound and text, and always shows a notification.

#### Notification channels

| Channel | Used for | Behavior |
| --- | --- | --- |
| Novas tarefas | New tasks and revisions | Alarm-style: `USAGE_ALARM` sound, `CATEGORY_ALARM`, vibration, bypasses DND when DND access is granted |
| Entregas | Assignments for Líderes Gerais / de Rua; delivery requests for Fechamento | Alarm-style |
| Prazos | Internal-deadline, escalation and lote reminders | Alarm-style |
| Avisos | Avisos from Fechamento | High; alarm-style when urgente |
| Status | Status changes, reports, confirmations | Normal (high for Fechamento) |
| Erros | Operational alerts (admins only) | High |

#### Screens (v1), by role

- **All:** onboarding / health (invite → roles; green/red checks for notification permission, each channel, DND access, battery-optimization exemption, OEM autostart links for Xiaomi, Motorola and Samsung; **"Testar notificação"** sends a real push end to end; health is reported to the api so the admin sees who is reachable); placar; self-update (checks `apk/version.json` in Cloud Storage).
- **Líder de Setor / Fechamento de Setor:** Tarefas do setor (status, deadline, link, subsetor); status buttons; hand Lote tasks to Fechamento with conteúdo; reports and delivery requests; assign a task to a subsetor.
- **Líder Geral / de Rua:** Minhas entregas (accept, a caminho, realizada + score); availability toggle.
- **Líder Geral:** also entering lote times and places at the start.
- **All:** Avisos (with Ciente).
- **Mesa (Rua):** same as Líder de Setor, for Rua.
- **Fechamento:** A confirmar (receipts and reports); Entregas (requests, assign a líder with free/busy and conflict warnings); Líderes Gerais (who is where, until when); Lotes (checklist: conteúdo, embalada, conferida; responsável and ficha state; Ficha de Lote draft; photo of the signed ficha); Enviar aviso (targets, urgency, who acknowledged).

#### Platform constraints

- **Android developer verification (Brazil, since 30 Sep 2026):** we use Google's free **limited distribution** account, assuming its device cap is **50** (reported raised from 20; not confirmed). Up to ~30 users fits. If the cap turns out to be 20: app for Líderes Gerais / de Rua and Fechamento first (they depend on loud, timely notifications the most), Telegram for the rest; or full verification.
- Full-screen intents need a user grant on Android 14+; not in v1.

### 7.8 Web panel

Server-rendered HTML from `ats serve` (Go `html/template`), with **htmx** for partial updates, **Server-Sent Events** for live updates without refreshing, and **SortableJS** for drag and drop. No frontend build step; static assets are embedded in the binary. Works on phones (iOS users get the panel instead of an app).

What each role sees follows §4. Pages:

- **Quadro** (kanban): columns = statuses (§5.5), cards colored by setor with number, title, categoria, lote / Fora de Lote, deadline countdown, points, pending-report badge, assigned líder. Filters: setor, subsetor, lote, Fora de Lote, "a confirmar", "próximas" (internal deadline within 15 / 30 / 60 min, like 2015's "Próximas tarefas"). Dragging a card is a status change and goes through the same rules: a move you're not allowed to make snaps back, a move that needs confirmation becomes a pending report.
- **Tarefa**: everything about a task: parsed fields, link, task images, PDF, revisions with what changed, status history, reports, delivery, conteúdo (Lote), setor/subsetor reassignment.
- **A confirmar** (Fechamento): pending receipts and reports, confirm / reject with reason.
- **Entregas** (Fechamento): requests, líderes gerais with free / busy until / indisponível, assignment with conflict warnings, active deliveries.
- **Lotes**: time, place, Líder Geral, responsável; checklist (conteúdo, embalada, conferida); **Ficha de Lote** print view; ficha state; upload of the signed-ficha photo.
- **Placar**: total, per setor, categoria and lote, pending.
- **Avisos**: send (Fechamento) and history with who acknowledged.
- **Admin**: categoria → setor mapping on the spot, people, roles and invites, scrape runs and health.

### 7.10 Archive

`archive/<gincana>/<task number>/<revision hash>/` with `page.html`, `task.pdf`, `parsed.json` and `images/` (pictures embedded in the task, e.g. Rua's location pictures; forwarded in notifications and attached to the Vikunja card) in Cloud Storage. Written once, never modified.

## 8. Reliability rules

1. **Discovery is never blocked** by fetching, parsing, Chrome, notifications or the server. "Task N exists" is recorded first.
2. **Every external call has a timeout.** No `http.DefaultClient`, no `Must*`.
3. **No panics cross a task or request boundary.**
4. **Degrade, don't go quiet.** A parse failure still notifies with the link. A PDF failure still delivers. A Telegram or FCM outage doesn't affect the other channel or the panel.
5. **Restart is always safe.** State is in Postgres; deliveries are idempotent or at-least-once with dedup by external ID.
6. **Bounded retries with backoff**, then an admin alert.
7. **Config errors fail at deploy** (`ats check`), not mid-event.
8. **Manual way in.** `/tarefa <link>` injects a task into the same pipeline if the organizadora's site changes mid-event.
9. **No secrets in the repo.** Tokens, service-account keys and the APK signing key live in Secret Manager or env files outside git.

## 9. Monitoring and alerts

| Check | Mechanism | Alerts when |
| --- | --- | --- |
| Poller alive | Dead-man service (e.g. healthchecks.io) on the cron schedule | No ping within the expected window |
| Poller healthy | Run reports failure + admin chat | Scrape errors, lock stuck |
| Suspicious scrape | Compare with previous run | Task count drops sharply or to zero; unmapped categoria |
| Parse quality | Per task | `partial` / `failed` |
| Delivery stuck | Outbox | A notification exceeds max attempts |
| Tick alive | Dead-man check pinged by `/tick` | Reminders, escalations, retries stopped |
| Server up | Dead-man check pinged by `/tick`, plus a Cloud Run uptime check on `/healthz` | Panel or API down |
| Reachability | App health reports, `/start` status | Before the event: who is red or not onboarded |

The dead-man service is outside GCP on purpose: a monitor cannot run on the thing it monitors.

## 10. Configuration

One YAML per gincana, committed. No secrets, and **no personal data**: people are registered through invites and stored only in the database.

```yaml
gincana:
  id: liberato-2027
  name: "Liberato 2027"
  timezone: America/Sao_Paulo
  window: { start: 2027-04-10T08:00, end: 2027-04-10T16:00 }   # placeholder: 2nd Saturday of April 2027

setores:
  artistica: { name: "Artística", color: "e8590c", telegram_chat: -100…, subsetores: [danca, construcao, midias] }
  charada:   { name: "Charada",   color: "…",      telegram_chat: -100… }
  diversas:  { name: "Diversas",  color: "…",      telegram_chat: -100…, subsetores: [documentos, objetos] }
  esportiva: { name: "Esportiva", color: "…",      telegram_chat: -100… }
  rua:       { name: "Rua",       color: "…",      telegram_chat: -100…, subsetores: [massa, pontos, mesa] }

source:
  kind: blackout
  gincana_hash: "<g= value from the site>"
  categorias:                       # organizer categoria ID → { name, setor }; initial mapping, changeable on the spot
    d81abdbc46a5f2c4484509cc1e92890d: { name: "Artísticas",      setor: artistica }
    f61bf06e01216518319062191ad95211: { name: "Confecção",       setor: artistica, subsetor: construcao }
    c50ac453d1925717378613d277d83d49: { name: "Mídia",           setor: artistica, subsetor: midias }
    80d96e358cca5664e005f3614c693558: { name: "Lógicas",         setor: charada }
    7c5457dac4ef829a56fcb1280cee2948: { name: "Surpresa",        setor: diversas }
    7f4a15d9285ccbdc51baa8db839db330: { name: "Diversas",        setor: diversas }
    928705d9fbcfa45c04ba468ff7d1da50: { name: "Esportivas",      setor: esportiva }
    2e3280240557b6ed8e25072e8db81d13: { name: "Rua",             setor: rua }
    0094e9a3bd9ce1038f9c009b6e31b24b: { name: "Caças (Objetos)", setor: rua }
    93d99da798e3f2cd6a6cd39a249a45f1: { name: "Relíquias",       setor: rua }
  fallback_setor: diversas

schedule:
  main: "1-59/5 * * * *"
  burst: [0s, 40s, 80s]
  safety_net: "3-59/5 * * * *"

telegram:
  fechamento_chat: -100…
  lideres_gerais_chat: -100…
  admin_chat: -100…

lideres_gerais:
  count: 4
  lider_de_rua_can_replace: { lote: fora, setor: rua }   # Líder de Rua may deliver Fora de Lote Rua tasks

# lotes: entered at the start of the gincana (app or /lote), not in config

ficha_template: blackout            # per-organizadora layout of the Ficha de Lote draft

deadlines:
  internal_margin: 20m

statuses:                            # §5.5; confirm: true = needs Fechamento's confirmation unless Fechamento set it
  - { id: pendente,     name: "Pendente" }
  - { id: andamento,    name: "Em andamento" }
  - { id: busca_item,   name: "Em busca de item" }
  - { id: com_fech,     name: "Entregue à Fechamento", lote_only: true, confirm: true }
  - { id: entregue,     name: "Entregue",      confirm: true }
  - { id: pontuada,     name: "Pontuada",      confirm: true, score: true }
  - { id: nao_pont,     name: "Não pontuada",  confirm: true }
  - { id: nao_entregue, name: "Não entregue",  fechamento_only: true }

permissions:                         # defaults from §4; override per gincana
  lider_setor:      { set_status: [andamento, busca_item, com_fech], report_fora: [entregue, pontuada, nao_pont], conteudo: true, request_entrega: true, assign_subsetor: true }
  fechamento_setor: { same_as: lider_setor }
  mesa:             { setor: rua, same_as: lider_setor }
  lider_geral:      { entregas: true, report_fora: [entregue, pontuada, nao_pont], report_lote: [entregue, pontuada, nao_pont] }
  lider_rua:        { entregas: true, report_fora: [entregue, pontuada, nao_pont] }   # Fora de Lote Rua only
  fechamento:       { all: true, avisos: true }
```

CLI:

- `ats poll` — one scheduled execution. `ats serve` — web panel, API, webhook, tick.
- `ats migrate` — apply DB migrations.
- `ats check` — validate config, reach every chat with a test message, scrape the live site once without delivering, report discovery and parse results.
- `ats replay <fixture>` — run discovery and parsing against saved HTML.
- `ats invite --role … [--setor …]` — create invite codes.

## 11. Deployment

### Cloud (GCP)

- Artifact Registry (one image), Cloud Run Job (`poll`), Cloud Run service (`serve`, min instances 0, raised to 1 by `up --event`), three Cloud Scheduler jobs (main, safety net, tick), Cloud SQL Postgres, one Cloud Storage bucket, Secret Manager, service accounts per component.
- Infra as code (Terraform or one script): `up` a few weeks before (create Cloud SQL, deploy); `up --event` the day before (dedicated-core Cloud SQL, deny-maintenance period, schedulers enabled for the window); `down` after (export archive and database, delete Cloud SQL).
- Cost to verify before committing: Cloud SQL smallest instance per hour while running; Cloud Run, Scheduler (3 jobs) and Storage free tiers.

### Local / fallback

- `ats serve` and `ats poll` run anywhere with Postgres (development uses Postgres in a container). In an emergency, a laptop restored from the latest `pg_dump` can run the whole thing.

## 12. Repository layout

Greenfield, on the orphan branch `main`. The 2025 code stays on `master` (tag it `v2025`).

```
cmd/ats/            single binary: poll, serve, admin commands
internal/source/    Source interface; blackout/
internal/parse/     HTML (now), PDF / OCR (later)
internal/db/        Postgres schema, migrations, queries
internal/domain/    tasks, lotes, fichas, entregas, statuses, reports, roles, avisos, placar
internal/web/       panel: handlers, templates, static assets (htmx, SortableJS)
internal/api/       JSON API for the app, Telegram webhook, tick
internal/notify/    outbox, Telegram, FCM
internal/archive/   Cloud Storage
android/            Kotlin app (Gradle project)
config/             one YAML per gincana
deploy/             infra as code, systemd units
docs/
testdata/
```

## 13. Open questions

None right now. New ones go here as they come up.

## 14. Decisions log

| Date | Decision |
| --- | --- |
| 2026-12-12 | Greenfield rewrite on orphan branch `main`. Uptime and simple operation over performance. |
| 2026-12-12 | ~~Vikunja stays as Fechamento's board, self-hosted on the HQ LAN.~~ Superseded below. |
| 2026-12-12 | Notifications: sideloaded Android app + Telegram (iOS and fallback). |
| 2026-12-12 | Scrape on the 5-minute posting cadence at +1 min, with burst and safety net. |
| 2026-12-12 | Parsing designed for HTML/PDF/images, **only HTML implemented** until the 2027 organizadora and format are known. |
| 2026-12-12 | Categorias map to configurable setores; a task keeps its categoria. |
| 2026-12-12 | ~~Placar as a long-lived Vikunja card.~~ Superseded: Placar page in the panel, plus `/placar` and an app screen. |
| 2026-12-12 | Proper network-reachable database (Postgres). |
| 2026-12-12 | Placeholder gincana window: Saturday 2027-04-10, 08:00–16:00. |
| 2026-12-12 | Setores report status/scores; Fechamento is notified of every change and confirms outcomes. |
| 2026-12-12 | Limited-distribution developer account (≤ ~30 users expected). `minSdk` 28. |
| 2026-12-12 | Lote vs Fora de Lote modeled explicitly (§5.2). |
| 2026-12-12 | Users are Líderes de Setor, Fechamentos de Setor, Líderes Gerais / de Rua and Fechamento only; common members don't use the tool. One equipe per deployment. |
| 2026-12-12 | Líderes Gerais / de Rua modeled as a resource Fechamento allocates to deliveries (§5.3). Fechamento always assigns. |
| 2026-12-12 | Lote times and places are entered at the start of the gincana (announced in person to the Líderes Gerais). One Líder Geral per lote delivery. |
| 2026-12-12 | Lote packing tracked per task (conteúdo, embalada, conferida); the tool drafts the Ficha de Lote and stores a photo of the signed one. |
| 2026-12-12 | Optional subsetores per setor; no subsetor chats. |
| 2026-12-12 | Ficha de Lote pre-built digitally from a per-organizadora template and transcribed by hand by a responsável in Fechamento; changes after transcription raise an alert. No devices at lote deliveries. |
| 2026-12-12 | Mesa (Rua) is its own role. |
| 2026-12-12 | Mapeamento tooling out of scope for now. |
| 2026-12-12 | Fechamento sends avisos centrally (everyone, setores, roles, people), with acknowledgments. Tool users only. |
| 2026-12-12 | Categoria → setor mapping and a task's setor are changeable on the spot by Fechamento. Caças (Objetos) and Relíquias → Rua by default. |
| 2026-12-12 | Database: Cloud SQL Postgres, only during the season; dedicated core and a deny-maintenance period for the event. |
| 2026-12-12 | Assume a device cap of 50 for the limited-distribution account. |
| 2026-12-12 | Mesa has Líder de Setor permissions for Rua, nothing more or less. |
| 2026-12-12 | Fechamento de Setor has the same permissions as Líder de Setor; both (and Mesa) can request deliveries. |
| 2026-12-12 | "Pronta para entrega" replaced by **Entregue à Fechamento** (Lote only): set by the setor, receipt confirmed by Fechamento. Fora de Lote readiness = a delivery request. |
| 2026-12-12 | **Drop Vikunja; own stack.** Fechamento's needs (deliveries, lotes, scores, confirmations, avisos) don't fit a generic task manager, and a fork would mean deep changes to a large codebase. One server-rendered web panel (Go templates + htmx + SSE + SortableJS) served by `ats serve` in the cloud. No Pi, no relay. |
| 2026-12-12 | Outcomes (Entregue / Pontuada / Não pontuada): Fora de Lote set by the setor or Líder Geral, Lote by Fechamento or Líder Geral. Anything not set by Fechamento needs its confirmation. |

## 15. Phases

**Phase 0: housekeeping** (before any code)
- Revoke the old Telegram bot token and change the old Vikunja password; both are in `master`'s history.
- Remove the README link to the 2015 sheet on `master`, and lock down the sheet and its hidden personal-data tab.
- Tag `master` as `v2025`; make `main` the default branch once it has code.

**Phase 1: core, local**
- Domain model, Postgres schema and migrations (local Postgres in development).
- Blackout source + HTML parser with fixture tests (2025 bugs as regression tests).
- `ats poll` with outbox and Telegram delivery to setor and Fechamento chats; `check`, `replay`.

**Phase 2: cloud + interaction over Telegram**
- Cloud SQL, Cloud Run job and service, schedulers, Secret Manager, dead-man checks, infra script.
- `ats serve`: Telegram webhook, invites and roles, status changes, reports and confirmations, delivery requests and assignment, reminders and escalations, lotes with packing checklist and Ficha de Lote draft, avisos, `/placar`.

**Phase 3 (two independent tracks, either order)**
- 3a, web panel: Quadro, Tarefa, A confirmar, Entregas, Lotes and Ficha, Placar, Avisos, Admin.
- 3b, Android app: FCM in poller and api; onboarding/health and the role screens (§7.7); self-update; developer account set up.

**Phase 4: extras**
- PDF/OCR parsing if the 2027 organizadora needs it; optional LLM summaries; anything the rehearsal shows we're missing.

**Before each gincana:** `up`, `ats check`, invites sent and redeemed, everyone all-green on the app's health screen, a rehearsal against Wayback captures, then enable the schedulers for the window.

## 16. Implementation status (2026-12-12)

Built and tested (Go, ~91% statement coverage across `internal/`, race detector clean, tests against a real Postgres):

- Config with strict validation; domain rules (§4, §5.5) as pure functions.
- Blackout source: per-categoria listing with `todos` cross-check, ISO-8859-1, footer parsed by label, embedded images; fixtures and a fake site in tests.
- Poller: lock, burst, record, fetch with retries, parse, archive, degraded "unreadable" notifications, details follow-up, unmapped categoria / partial parse / empty list / fetch exhaustion alerts, heartbeat.
- Outbox with leases, backoff, `retry_after`, dead letters with admin alert, threaded replies per task.
- People, roles, invites, one-time login links, sessions; status changes, reports, confirmations (panel and Telegram buttons), conteúdo, subsetor, setor moves, live categoria remap.
- Lotes: time/place from Líderes Gerais, Líder Geral and responsável, packing checklist, Ficha de Lote print view with warnings, ficha state and change alerts, lote delivery.
- Entregas: requests, assignment with eligibility (Líder de Rua rule) and conflict warnings, líder actions from the panel or Telegram buttons, availability, cancel; outcome reported on delivery.
- Avisos with Ciente (panel and Telegram), placar (panel and `/placar`), reminders on `/tick` (lote closing, lote without time, delivery without líder).
- Web panel with live updates; Telegram bot (`/start`, `/painel`, `/placar`, buttons); `ats` CLI; Dockerfile; GCP deploy script.

Not built yet:

- **Android app** (§7.7): no Android SDK on the build machine. FCM sending is not wired either.
- **PDF snapshots** via headless Chrome: interface spot left in the pipeline; Chrome wasn't available to verify an implementation.
- **PDF/OCR parsing** (§7.3): by decision, only when the 2027 organizadora needs it.
- **Task deadlines**: Blackout's delivery text is free-form, so per-task internal-deadline reminders (§5.7) need deadline parsing first. Lote reminders work.
- **Signed-ficha photo upload** (§5.4).
- **Task images in Telegram** (sendPhoto): images are archived and linked, not attached.
- **Device health reporting** (app).
- `deploy/gcp.sh` has not been run against a real project.
