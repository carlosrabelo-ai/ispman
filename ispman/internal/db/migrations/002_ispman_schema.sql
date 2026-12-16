-- ISPMan Multi-Tenant Schema

CREATE TABLE IF NOT EXISTS providers (
    id                    BIGSERIAL PRIMARY KEY,
    slug                  TEXT NOT NULL UNIQUE,
    name                  TEXT NOT NULL,
    domain                TEXT NOT NULL UNIQUE,
    panel_host            TEXT UNIQUE,
    radius_username_mode  TEXT NOT NULL DEFAULT 'plain' CHECK (radius_username_mode IN ('plain', 'prefix', 'realm')),
    radius_prefix         TEXT NOT NULL DEFAULT '',
    radius_realm          TEXT NOT NULL DEFAULT '',
    logo_url              TEXT NOT NULL DEFAULT '',
    support_phone         TEXT NOT NULL DEFAULT '',
    dial_phone            TEXT NOT NULL DEFAULT '',
    primary_dns           TEXT NOT NULL DEFAULT '',
    secondary_dns         TEXT NOT NULL DEFAULT '',
    smtp_host             TEXT NOT NULL DEFAULT '',
    pop_host              TEXT NOT NULL DEFAULT '',
    website_url           TEXT NOT NULL DEFAULT '',
    downloads_url         TEXT NOT NULL DEFAULT '',
    legal_name            TEXT NOT NULL DEFAULT '',
    address               TEXT NOT NULL DEFAULT '',
    zip_code              TEXT NOT NULL DEFAULT '',
    contact_email         TEXT NOT NULL DEFAULT '',
    active                BOOLEAN NOT NULL DEFAULT TRUE,
    created_at            TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS plans (
    id             BIGSERIAL PRIMARY KEY,
    provider_id    BIGINT NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
    code           TEXT NOT NULL,
    name           TEXT NOT NULL,
    radius_group   TEXT NOT NULL DEFAULT 'PPP',
    download_kbps  INTEGER NOT NULL DEFAULT 0,
    upload_kbps    INTEGER NOT NULL DEFAULT 0,
    monthly_price  NUMERIC(10, 2) NOT NULL DEFAULT 0.00,
    sync_radius    BOOLEAN NOT NULL DEFAULT TRUE,
    active         BOOLEAN NOT NULL DEFAULT TRUE,
    created_at     TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    UNIQUE (provider_id, code)
);

CREATE TABLE IF NOT EXISTS areas (
    id          BIGSERIAL PRIMARY KEY,
    provider_id BIGINT NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
    code        TEXT NOT NULL,
    name        TEXT NOT NULL,
    active      BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    UNIQUE (provider_id, code)
);

CREATE TABLE IF NOT EXISTS provider_nas (
    provider_id BIGINT NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
    nas_id      INTEGER NOT NULL REFERENCES nas(id) ON DELETE CASCADE,
    PRIMARY KEY (provider_id, nas_id)
);

CREATE TABLE IF NOT EXISTS payment_methods (
    code       TEXT PRIMARY KEY,
    label      TEXT NOT NULL,
    category   TEXT NOT NULL CHECK (category IN ('payer', 'trial', 'courtesy', 'partner')),
    is_payer   BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS subscribers (
    id                    BIGSERIAL PRIMARY KEY,
    provider_id           BIGINT NOT NULL REFERENCES providers(id) ON DELETE RESTRICT,
    username              TEXT NOT NULL,
    radius_username       TEXT NOT NULL UNIQUE,
    password_plain        TEXT NOT NULL,
    contract_number       TEXT NOT NULL DEFAULT '',
    person_type           CHAR(1) NOT NULL DEFAULT 'F' CHECK (person_type IN ('F', 'J')),
    name                  TEXT NOT NULL,
    address1              TEXT NOT NULL DEFAULT '',
    address2              TEXT NOT NULL DEFAULT '',
    neighborhood          TEXT NOT NULL DEFAULT '',
    zip_code              TEXT NOT NULL DEFAULT '',
    city                  TEXT NOT NULL DEFAULT '',
    state                 TEXT NOT NULL DEFAULT 'MT',
    phone1                TEXT NOT NULL DEFAULT '',
    phone2                TEXT NOT NULL DEFAULT '',
    phone3                TEXT NOT NULL DEFAULT '',
    doc1                  TEXT NOT NULL DEFAULT '',
    doc2                  TEXT NOT NULL DEFAULT '',
    static_ip             TEXT NOT NULL DEFAULT '',
    area_id               BIGINT REFERENCES areas(id) ON DELETE SET NULL,
    plan_id               BIGINT REFERENCES plans(id) ON DELETE SET NULL,
    payment_method_code   TEXT REFERENCES payment_methods(code) ON DELETE SET NULL,
    partner_subscriber_id BIGINT REFERENCES subscribers(id) ON DELETE SET NULL,
    status                TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'blocked', 'canceled')),
    enrolled_at           DATE NOT NULL DEFAULT CURRENT_DATE,
    blocked_at            DATE,
    canceled_at           DATE,
    created_at            TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    UNIQUE (provider_id, username)
);

CREATE INDEX IF NOT EXISTS subscribers_provider_status_idx ON subscribers (provider_id, status);
CREATE INDEX IF NOT EXISTS subscribers_provider_name_idx ON subscribers (provider_id, name);

CREATE TABLE IF NOT EXISTS operators (
    id            BIGSERIAL PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE,
    name          TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('viewer', 'attendant', 'manager', 'admin', 'superadmin')),
    provider_id   BIGINT REFERENCES providers(id) ON DELETE SET NULL,
    active        BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS sessions (
    token_hash         TEXT PRIMARY KEY,
    operator_id        BIGINT NOT NULL REFERENCES operators(id) ON DELETE CASCADE,
    active_provider_id BIGINT REFERENCES providers(id) ON DELETE SET NULL,
    expires_at         TIMESTAMP WITH TIME ZONE NOT NULL,
    created_at         TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS sessions_expires_idx ON sessions (expires_at);
