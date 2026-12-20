-- Esquema inicial endurecido de TI-Tickets OTIC v2
-- Compatible conceptualmente con datos históricos de v1 (tickets + bitacora_actividades)

CREATE TABLE IF NOT EXISTS usuarios (
    id                 SERIAL PRIMARY KEY,
    usuario            VARCHAR(64)  NOT NULL UNIQUE,
    nombre_completo    VARCHAR(120) NOT NULL,
    password_hash      TEXT         NOT NULL,
    rol                VARCHAR(20)  NOT NULL CHECK (rol IN ('admin', 'tecnico')),
    activo             BOOLEAN      NOT NULL DEFAULT TRUE,
    eliminado_en       TIMESTAMPTZ,
    debe_cambiar_clave BOOLEAN      NOT NULL DEFAULT TRUE,
    telegram_user_id   BIGINT       UNIQUE,
    ultimo_login       TIMESTAMPTZ,
    ultima_actividad   TIMESTAMPTZ,
    creado_en          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    actualizado_en     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT usuarios_usuario_lowercase CHECK (usuario = LOWER(usuario))
);

CREATE TABLE IF NOT EXISTS sesiones (
    id               BIGSERIAL PRIMARY KEY,
    token_hash       BYTEA        NOT NULL UNIQUE,
    usuario_id       INTEGER      NOT NULL REFERENCES usuarios(id),
    creada_en        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    ultima_actividad TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    expira_en        TIMESTAMPTZ  NOT NULL,
    revocada_en      TIMESTAMPTZ,
    ip               VARCHAR(64)  NOT NULL DEFAULT '',
    user_agent       VARCHAR(255) NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_sesiones_usuario_activas
    ON sesiones (usuario_id)
    WHERE revocada_en IS NULL;
CREATE INDEX IF NOT EXISTS idx_sesiones_expira_en ON sesiones (expira_en);

CREATE TABLE IF NOT EXISTS tickets (
    id_ticket           SERIAL PRIMARY KEY,
    nombre              VARCHAR(120) NOT NULL,
    oficina             VARCHAR(60)  NOT NULL DEFAULT '',
    centro              VARCHAR(120) NOT NULL,
    cargo               VARCHAR(120) NOT NULL DEFAULT '',
    categoria           VARCHAR(60)  NOT NULL DEFAULT 'Otro',
    falla               TEXT         NOT NULL,
    status              VARCHAR(20)  NOT NULL DEFAULT 'Por Atender'
                            CHECK (status IN ('Por Atender', 'En proceso', 'Resuelto')),
    atendido_por_id     INTEGER      REFERENCES usuarios(id),
    atendido_por        VARCHAR(120),
    solucion            TEXT,
    fecha_creacion      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    fecha_en_proceso    TIMESTAMPTZ,
    fecha_resolucion    TIMESTAMPTZ,
    telegram_token_hash BYTEA        UNIQUE,
    telegram_chat_id    BIGINT,
    telegram_topic_id   INTEGER,
    telegram_vinculado_en TIMESTAMPTZ,
    creado_manual       BOOLEAN      NOT NULL DEFAULT FALSE,
    creado_por_id       INTEGER      REFERENCES usuarios(id)
);

CREATE INDEX IF NOT EXISTS idx_tickets_fecha_creacion ON tickets (fecha_creacion DESC);
CREATE INDEX IF NOT EXISTS idx_tickets_status ON tickets (status);
CREATE INDEX IF NOT EXISTS idx_tickets_atendido_por_id ON tickets (atendido_por_id);
CREATE INDEX IF NOT EXISTS idx_tickets_fecha_resolucion ON tickets (fecha_resolucion);
CREATE INDEX IF NOT EXISTS idx_tickets_centro_norm ON tickets (LOWER(TRIM(centro)));
CREATE INDEX IF NOT EXISTS idx_tickets_nombre_norm ON tickets (LOWER(TRIM(nombre)));
CREATE INDEX IF NOT EXISTS idx_tickets_oficina_norm ON tickets (LOWER(TRIM(oficina)));
CREATE INDEX IF NOT EXISTS idx_tickets_categoria ON tickets (categoria);
CREATE INDEX IF NOT EXISTS idx_tickets_telegram_chat ON tickets (telegram_chat_id) WHERE telegram_chat_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_tickets_telegram_topic ON tickets (telegram_topic_id) WHERE telegram_topic_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS ticket_adjuntos (
    id           BIGSERIAL PRIMARY KEY,
    ticket_id    INTEGER      NOT NULL REFERENCES tickets(id_ticket) ON DELETE CASCADE,
    storage_name VARCHAR(128) NOT NULL UNIQUE,
    mime_type    VARCHAR(32)  NOT NULL CHECK (mime_type IN ('image/png', 'image/jpeg')),
    size_bytes   INTEGER      NOT NULL CHECK (size_bytes > 0),
    creado_en    TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ticket_adjuntos_ticket_id ON ticket_adjuntos (ticket_id);

CREATE TABLE IF NOT EXISTS ticket_mensajes (
    id                  BIGSERIAL PRIMARY KEY,
    ticket_id           INTEGER      NOT NULL REFERENCES tickets(id_ticket) ON DELETE CASCADE,
    origen              VARCHAR(20)  NOT NULL CHECK (origen IN ('usuario', 'tecnico', 'sistema')),
    autor_id            INTEGER      REFERENCES usuarios(id),
    autor_nombre        VARCHAR(120) NOT NULL,
    mensaje             TEXT         NOT NULL,
    telegram_message_id BIGINT,
    creado_en           TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ticket_mensajes_ticket_id ON ticket_mensajes (ticket_id, creado_en);

CREATE TABLE IF NOT EXISTS bitacora_actividades (
    id                           SERIAL PRIMARY KEY,
    titulo_actividad             VARCHAR(200) NOT NULL,
    descripcion                  TEXT         NOT NULL,
    recomendaciones_estrategicas TEXT         NOT NULL DEFAULT '',
    usuario_id                   INTEGER      REFERENCES usuarios(id),
    tecnico                      VARCHAR(120) NOT NULL,
    fecha_actividad              DATE         NOT NULL DEFAULT CURRENT_DATE,
    creado_en                    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    actualizado_en               TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_bitacora_fecha ON bitacora_actividades (fecha_actividad DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_bitacora_usuario_id ON bitacora_actividades (usuario_id);

CREATE TABLE IF NOT EXISTS auditoria (
    id            BIGSERIAL PRIMARY KEY,
    actor_id      INTEGER      REFERENCES usuarios(id),
    actor_usuario VARCHAR(64),
    accion        VARCHAR(64)  NOT NULL,
    detalle       JSONB        NOT NULL DEFAULT '{}'::jsonb,
    ip            VARCHAR(64)  NOT NULL DEFAULT '',
    creado_en     TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_auditoria_creado_en ON auditoria (creado_en DESC);
