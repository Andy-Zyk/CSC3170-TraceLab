.PHONY: dev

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
