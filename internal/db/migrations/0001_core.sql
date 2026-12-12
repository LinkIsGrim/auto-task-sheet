-- Core: gincana, setores, categorias, tasks and their revisions, outbox,
-- scrape runs. See docs/design.md §5 and §7.1.

CREATE TABLE gincana (
    id         text PRIMARY KEY,
    name       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE setor (
    gincana_id    text NOT NULL REFERENCES gincana ON DELETE CASCADE,
    id            text NOT NULL,
    name          text NOT NULL,
    color         text NOT NULL DEFAULT '',
    telegram_chat bigint NOT NULL DEFAULT 0,
    PRIMARY KEY (gincana_id, id)
);

CREATE TABLE subsetor (
    gincana_id text NOT NULL,
    setor_id   text NOT NULL,
    id         text NOT NULL,
    PRIMARY KEY (gincana_id, setor_id, id),
    FOREIGN KEY (gincana_id, setor_id) REFERENCES setor ON DELETE CASCADE
);

-- The live categoria → setor mapping. Seeded from the config; Fechamento can
-- change it during the gincana, and the config never overwrites that.
CREATE TABLE categoria (
    gincana_id  text NOT NULL,
    id          text NOT NULL,
    name        text NOT NULL,
    setor_id    text NOT NULL,
    subsetor_id text,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (gincana_id, id),
    FOREIGN KEY (gincana_id, setor_id) REFERENCES setor
);

CREATE TABLE task (
    id                  bigserial PRIMARY KEY,
    gincana_id          text NOT NULL REFERENCES gincana ON DELETE CASCADE,
    number              int NOT NULL,
    number_label        text NOT NULL,
    title               text NOT NULL,
    categoria_id        text,          -- organizer categoria; NULL = not in the config
    setor_id            text NOT NULL,
    subsetor_id         text,
    lote                int NOT NULL DEFAULT 0,   -- 0 = Fora de Lote
    status              text NOT NULL DEFAULT 'pendente',
    max_points          int,
    points              int,
    current_revision_id bigint,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (gincana_id, number),
    FOREIGN KEY (gincana_id, setor_id) REFERENCES setor
);

CREATE TABLE task_revision (
    id             bigserial PRIMARY KEY,
    task_id        bigint NOT NULL REFERENCES task ON DELETE CASCADE,
    seq            int NOT NULL,
    organizer_id   text NOT NULL,
    link           text NOT NULL,
    title          text NOT NULL,
    posted_at      timestamptz,
    discovered_at  timestamptz NOT NULL DEFAULT now(),
    fetch_attempts int NOT NULL DEFAULT 0,
    fetch_error    text,
    fetched_at     timestamptz,
    parse_status   text,          -- ok / partial / failed; NULL until fetched
    parsed         jsonb,
    archive_prefix text,
    UNIQUE (task_id, seq),
    UNIQUE (task_id, organizer_id)
);
CREATE INDEX task_revision_organizer ON task_revision (organizer_id);
CREATE INDEX task_revision_unfetched ON task_revision (task_id) WHERE fetched_at IS NULL;

ALTER TABLE task ADD FOREIGN KEY (current_revision_id) REFERENCES task_revision DEFERRABLE INITIALLY DEFERRED;

-- Pending notifications. Rows are claimed with a lease, so two dispatchers
-- never send the same row at once; delivery is at-least-once.
CREATE TABLE outbox (
    id              bigserial PRIMARY KEY,
    gincana_id      text NOT NULL REFERENCES gincana ON DELETE CASCADE,
    channel         text NOT NULL,            -- telegram, fcm
    target          text NOT NULL,            -- chat id, topic, token
    kind            text NOT NULL,            -- new_task, revision, alert, ...
    task_id         bigint REFERENCES task ON DELETE CASCADE,
    payload         jsonb NOT NULL,
    dedup_key       text NOT NULL UNIQUE,
    status          text NOT NULL DEFAULT 'pending',  -- pending, sent, dead
    attempts        int NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_error      text,
    external_id     text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    sent_at         timestamptz
);
CREATE INDEX outbox_due ON outbox (next_attempt_at) WHERE status = 'pending';
CREATE INDEX outbox_task_target ON outbox (task_id, channel, target) WHERE status = 'sent';

CREATE TABLE scrape_run (
    id          bigserial PRIMARY KEY,
    gincana_id  text NOT NULL REFERENCES gincana ON DELETE CASCADE,
    started_at  timestamptz NOT NULL,
    finished_at timestamptz NOT NULL,
    listings    int NOT NULL,
    new_tasks   int NOT NULL,
    revisions   int NOT NULL,
    fetched     int NOT NULL,
    errors      text[] NOT NULL DEFAULT '{}',
    ok          boolean NOT NULL
);
CREATE INDEX scrape_run_recent ON scrape_run (gincana_id, started_at DESC);
