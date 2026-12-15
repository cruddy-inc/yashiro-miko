-- Modify "cases_closed" table
ALTER TABLE "azami"."cases_closed" ALTER COLUMN "payload" TYPE bytea USING convert_to("payload"::text, 'UTF8');
