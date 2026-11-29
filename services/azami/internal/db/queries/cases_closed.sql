-- name: InsertCasesClosed :exec
INSERT INTO azami.cases_closed (
    case_id,
    tenant_id,
    payer_iban_hash,
    payee_iban_hash,
    payload,
    status,
    created_at
) VALUES (
    sqlc.arg('case_id')::text,
    sqlc.arg('tenant_id')::text,
    sqlc.arg('payer_iban_hash')::text,
    sqlc.arg('payee_iban_hash')::text,
    sqlc.arg('payload')::jsonb,
    sqlc.arg('status')::text,
    CURRENT_TIMESTAMP
) ON CONFLICT (case_id) DO NOTHING;

-- name: UpdateCasesClosed :exec
UPDATE azami.cases_closed
SET status = 'OPEN'
WHERE case_id = sqlc.arg('case_id') AND status = 'PENDING';

-- name: GetUpdatedCasesClosed :many
SELECT 
    case_id, 
    payload,
    status
FROM azami.cases_closed
WHERE status = 'PENDING' AND created_at >= NOW() - interval '3 days';

-- name: FinalizeCasesClosed :exec
UPDATE azami.cases_closed
SET status = 'CLOSED'
WHERE case_id = sqlc.arg('case_id') AND status = 'PENDING';

-- name: GetFinalizedCasesClosed :one
SELECT payload, tenant_id, payer_iban_hash, payee_iban_hash, amount
FROM azami.cases_closed
WHERE case_id = sqlc.arg('case_id');