-- name: GetFailedCasesOpened :many
SELECT * FROM yaotose.cases_opened
WHERE status = 'PENDING' AND published_at IS NOT NULL AND timeout <= EXTRACT(EPOCH FROM now())::bigint
LIMIT 500;

-- name: InsertCasesOpenedPublished :exec
UPDATE yaotose.cases_opened SET
    status = 'SENT',
    published_at = EXTRACT(EPOCH FROM now())::bigint
WHERE case_id = sqlc.arg('case_id');

-- name: UpdateCasesOpenedDeathApproach :exec
UPDATE yaotose.cases_opened SET
    retry_count = retry_count+1,
    timeout = EXTRACT(EPOCH FROM now())::bigint + (CASE WHEN retry_count <= 5 THEN POWER(2, retry_count+1)*60 ELSE 3600 END),
    status = CASE WHEN retry_count >= 15 THEN 'DEAD' ELSE status END
WHERE case_id = sqlc.arg('case_id');
