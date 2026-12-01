-- Modify "cases_opened" table
ALTER TABLE "yaotose"."cases_opened" ALTER COLUMN "kafka_case" TYPE bytea USING convert_to("kafka_case", 'UTF8');
