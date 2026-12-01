-- Modify "blacklist" table
ALTER TABLE "yaotose"."blacklist" DROP CONSTRAINT "blacklist_key_id_check", DROP COLUMN "key_id", DROP COLUMN "reason";
-- Modify "payer_payee" table
ALTER TABLE "yaotose"."payer_payee" DROP COLUMN "key_id";
