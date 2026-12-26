.PHONY: atlas-migrate

DIFF_NAME ?= migration

include .env
export

atlas-migrate:
	atlas migrate diff "${DIFF_NAME}" \
	--to "file://schema.sql" \
	--dir "file://migrations" \
	--dev-url "docker://postgres/18/dev"
atlas-apply:
	atlas migrate apply \
	--dir "file://migrations" \
	--url "${DATABASE_URL}"

docker-up:
	docker compose up -d
docker-down:
	docker compose down
