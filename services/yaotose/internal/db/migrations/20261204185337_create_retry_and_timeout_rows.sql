-- Modify "cases_opened" table
ALTER TABLE "yaotose"."cases_opened" ADD COLUMN "retry_count" integer NOT NULL DEFAULT 0, ADD COLUMN "timeout" bigint NOT NULL DEFAULT 0;
