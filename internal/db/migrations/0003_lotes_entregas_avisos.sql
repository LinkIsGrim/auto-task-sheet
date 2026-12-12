-- Lotes (with the Ficha de Lote), entregas and Líderes Gerais' availability,
-- avisos. See docs/design.md §5.2–§5.4 and §5.8.

CREATE TABLE lote (
    gincana_id     text NOT NULL REFERENCES gincana ON DELETE CASCADE,
    number         int NOT NULL CHECK (number > 0),
    at             timestamptz,            -- announced in person right before the gincana
    place          text NOT NULL DEFAULT '',
    lider_geral_id bigint REFERENCES person,
    responsavel_id bigint REFERENCES person, -- transcribes the ficha
    state          text NOT NULL DEFAULT 'aberto' CHECK (state IN ('aberto', 'entregue', 'com_resultado')),
    ficha_state    text NOT NULL DEFAULT 'rascunho' CHECK (ficha_state IN ('rascunho', 'transcrita', 'assinada')),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (gincana_id, number)
);

CREATE TABLE entrega (
    id           bigserial PRIMARY KEY,
    gincana_id   text NOT NULL REFERENCES gincana ON DELETE CASCADE,
    task_id      bigint NOT NULL REFERENCES task ON DELETE CASCADE,
    state        text NOT NULL DEFAULT 'solicitada'
                 CHECK (state IN ('solicitada', 'atribuida', 'aceita', 'a_caminho', 'realizada', 'cancelada')),
    place        text NOT NULL DEFAULT '',
    earliest     timestamptz,
    notes        text NOT NULL DEFAULT '',
    requested_by bigint REFERENCES person,
    lider_id     bigint REFERENCES person,
    assigned_by  bigint REFERENCES person,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
-- One active delivery per task.
CREATE UNIQUE INDEX entrega_active_task ON entrega (task_id) WHERE state NOT IN ('realizada', 'cancelada');
CREATE INDEX entrega_lider ON entrega (lider_id) WHERE state IN ('atribuida', 'aceita', 'a_caminho');

CREATE TABLE lider_availability (
    person_id  bigint PRIMARY KEY REFERENCES person ON DELETE CASCADE,
    available  boolean NOT NULL DEFAULT true,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE aviso (
    id         bigserial PRIMARY KEY,
    gincana_id text NOT NULL REFERENCES gincana ON DELETE CASCADE,
    text       text NOT NULL,
    urgent     boolean NOT NULL DEFAULT false,
    targets    text NOT NULL,              -- human-readable summary, e.g. "Setores: Rua, Artística"
    sender_id  bigint REFERENCES person,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE aviso_recipient (
    aviso_id  bigint NOT NULL REFERENCES aviso ON DELETE CASCADE,
    person_id bigint NOT NULL REFERENCES person ON DELETE CASCADE,
    acked_at  timestamptz,
    PRIMARY KEY (aviso_id, person_id)
);
CREATE INDEX aviso_recipient_person ON aviso_recipient (person_id) WHERE acked_at IS NULL;

-- Live updates for the new pages: reuse the task channel with id 0, which
-- the panel treats as "something changed, refresh lists".
CREATE FUNCTION notify_other_change() RETURNS trigger AS $$
BEGIN
    PERFORM pg_notify('ats_task_' || current_schema(), NEW.gincana_id || ':0');
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER lote_changed AFTER INSERT OR UPDATE ON lote FOR EACH ROW EXECUTE FUNCTION notify_other_change();
CREATE TRIGGER entrega_changed AFTER INSERT OR UPDATE ON entrega FOR EACH ROW EXECUTE FUNCTION notify_other_change();
CREATE TRIGGER aviso_changed AFTER INSERT ON aviso FOR EACH ROW EXECUTE FUNCTION notify_other_change();
