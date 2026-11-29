-- name: InsertCasesClosed :exec
INSERT INTO azami.cases_closed (
    case_id,
    payload,
    status,
    created_at
) VALUES (
    sqlc.arg('case_id')::text,
    sqlc.arg('payload')::bytea,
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