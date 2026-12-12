-- People, roles, invites and sessions; status history with reports and
-- confirmations; Lote packing fields. See docs/design.md §4 and §5.

CREATE TABLE person (
    id               bigserial PRIMARY KEY,
    gincana_id       text NOT NULL REFERENCES gincana ON DELETE CASCADE,
    name             text NOT NULL,
    telegram_user_id bigint UNIQUE,
    disabled         boolean NOT NULL DEFAULT false,
    created_at       timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE person_role (
    person_id bigint NOT NULL REFERENCES person ON DELETE CASCADE,
    role      text NOT NULL,
    setor_id  text NOT NULL DEFAULT '',   -- '' for roles that aren't per setor
    PRIMARY KEY (person_id, role, setor_id)
);

-- Secrets are stored hashed (SHA-256): a database leak doesn't hand out logins.
CREATE TABLE invite (
    code_hash  bytea PRIMARY KEY,
    person_id  bigint NOT NULL REFERENCES person ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    used_at    timestamptz
);

CREATE TABLE login_token (
    token_hash bytea PRIMARY KEY,
    person_id  bigint NOT NULL REFERENCES person ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz
);

CREATE TABLE session (
    token_hash   bytea PRIMARY KEY,
    person_id    bigint NOT NULL REFERENCES person ON DELETE CASCADE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL DEFAULT now()
);

-- Every status change, including reports waiting for Fechamento and their
-- confirmation or rejection.
CREATE TABLE status_change (
    id            bigserial PRIMARY KEY,
    task_id       bigint NOT NULL REFERENCES task ON DELETE CASCADE,
    kind          text NOT NULL CHECK (kind IN ('direct', 'report', 'system')),
    from_status   text NOT NULL,
    to_status     text NOT NULL,
    points        int,
    note          text NOT NULL DEFAULT '',
    person_id     bigint REFERENCES person,
    created_at    timestamptz NOT NULL DEFAULT now(),
    -- reports only:
    resolution    text CHECK (resolution IN ('confirmed', 'rejected', 'superseded')),
    resolved_by   bigint REFERENCES person,
    resolved_at   timestamptz,
    reject_reason text NOT NULL DEFAULT ''
);
CREATE INDEX status_change_task ON status_change (task_id, id);
CREATE INDEX status_change_pending ON status_change (task_id) WHERE kind = 'report' AND resolution IS NULL;

ALTER TABLE task
    ADD COLUMN pending_report_id bigint REFERENCES status_change,
    ADD COLUMN conteudo          text NOT NULL DEFAULT '',
    ADD COLUMN embalada          boolean NOT NULL DEFAULT false,
    ADD COLUMN conferida         boolean NOT NULL DEFAULT false,
    ADD COLUMN version           int NOT NULL DEFAULT 0;   -- bumped on every change, for live updates

-- Live updates: anything that changes a task notifies listeners (the web
-- panel's SSE streams) with the task id.
CREATE FUNCTION notify_task_change() RETURNS trigger AS $$
BEGIN
    -- One channel per schema, so separate deployments (and parallel tests)
    -- sharing a database don't hear each other.
    PERFORM pg_notify('ats_task_' || current_schema(), NEW.gincana_id || ':' || NEW.id::text);
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER task_changed AFTER INSERT OR UPDATE ON task
    FOR EACH ROW EXECUTE FUNCTION notify_task_change();
