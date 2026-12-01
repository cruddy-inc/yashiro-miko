-- Add new schema named "azami"
CREATE SCHEMA "azami";
-- Create "cases_closed" table
CREATE TABLE "azami"."cases_closed" (
  "case_id" text NOT NULL,
  "tenant_id" text NOT NULL,
  "payer_iban_hash" text NOT NULL,
  "payee_iban_hash" text NOT NULL,
  "amount" bigint NULL,
  "payload" jsonb NOT NULL,
  "status" text NOT NULL DEFAULT 'OPEN',
  "created_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT "cases_closed_case_id_pkey" PRIMARY KEY ("case_id")
);
-- Create index "idx_cases_closed_created_at" to table: "cases_closed"
CREATE INDEX "idx_cases_closed_created_at" ON "azami"."cases_closed" ("created_at");
