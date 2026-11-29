-- name: InsertBlacklist :exec
INSERT INTO yaotose.blacklist (
    tenant_id,
    iban_hash,
    ai_message,
    expires_at
) VALUES (
    sqlc.arg('tenant_id')::text,
    sqlc.arg('iban_hash')::text,
    sqlc.arg('ai_message')::text,
    now() + interval '24 hours'
) ON CONFLICT (tenant_id, iban_hash) DO UPDATE SET 
    ai_message = EXCLUDED.ai_message,
    expires_at = GREATEST(COALESCE(blacklist.expires_at, now()), now() + interval '24 hours');