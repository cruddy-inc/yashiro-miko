CREATE SCHEMA IF NOT EXISTS azami;

CREATE TABLE azami.cases_closed (
    case_id TEXT NOT NULL,
    CONSTRAINT cases_closed_case_id_pkey PRIMARY KEY (case_id),
    tenant_id TEXT NOT NULL,
    payer_iban_hash TEXT NOT NULL,
    payee_iban_hash TEXT NOT NULL,
    amount BIGINT,
    payload BYTEA NOT NULL,
    status TEXT NOT NULL DEFAULT 'OPEN',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_cases_closed_created_at ON azami.cases_closed (created_at);
