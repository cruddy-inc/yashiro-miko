-- name: InsertTransaction :exec
WITH payer_id AS (
    SELECT acc.account_id, acc.available_balance_minor
    FROM bank.accounts AS acc
    WHERE acc.iban = sqlc.arg('payer_iban')
    FOR UPDATE
),
payer_pay_id AS (
    SELECT pay.payment_id
    FROM bank.payment_orders AS pay
    WHERE pay.debtor_account_id = (SELECT account_id FROM payer_id)
)
INSERT INTO bank.transactions (
    account_id,
    payment_id,
    booking_date,
    value_date,
    direction,
    amount_minor,
    currency,
    balance_after_minor,
    scheme,
    counterparty_iban,
    remittance_info
) VALUES (
    (SELECT account_id FROM payer_id),
    (SELECT payment_id FROM payer_pay_id),
    sqlc.arg('booking_date')::date,
    CURRENT_DATE,
    'DEBIT',
    sqlc.arg('amount_minor')::bigint,
    sqlc.arg('currency')::text,
    (SELECT available_balance_minor FROM payer_id) - sqlc.arg('amount_minor')::bigint,
    sqlc.arg('scheme')::text,
    sqlc.arg('counterparty_iban')::text,
    sqlc.arg('remittance_info')::text
);

-- name: UpdateAccountBalance :exec
UPDATE bank.accounts AS acc
SET available_balance_minor = acc.available_balance_minor - sqlc.arg('amount_minor')::bigint
WHERE acc.iban = sqlc.arg('payer_iban');
