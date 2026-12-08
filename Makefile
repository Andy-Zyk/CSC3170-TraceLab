.PHONY: dev reset-demo reset-example reset-k90 exp-index

exp-index:
	sh scripts/run-index-exp.sh

reset-demo:
	docker compose down -v
	docker compose up -d --wait

reset-example: reset-demo
	docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d tracelab -c "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"
	docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d tracelab < db/01_schema.sql
	docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d tracelab < db/seeds/example.sql

reset-k90: reset-demo
	docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d tracelab -c "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"
	docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d tracelab < db/01_schema.sql
	docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d tracelab < db/seeds/concurrency_k90.sql

dev: web/node_modules/.package-lock.json
	docker compose up -d --wait
	@set -e; backend=$$(mktemp -d); \
	  trap 'if [ -n "$$server" ]; then kill "$$server" 2>/dev/null || true; fi; rm -f "$$backend/api"; rmdir "$$backend"' EXIT; \
	  trap 'exit 130' INT TERM; \
	  (cd api && go build -o "$$backend/api" .); \
	  "$$backend/api" & server=$$!; \
	  sleep 1; kill -0 "$$server"; \
	  npm --prefix web run dev

web/node_modules/.package-lock.json: web/package-lock.json web/package.json
	npm --prefix web ci
