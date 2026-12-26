-- name: DeleteExpiredCasesClosed :exec
DELETE FROM azami.cases_closed
WHERE status = 'PENDING' AND created_at <= NOW() - interval '3 days';
