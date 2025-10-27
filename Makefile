DB_URL=postgres://postgres:postgres@localhost:5432/tickets?sslmode=disable

.PHONY: demo stop

demo:
	@docker compose down -v || true
	@docker compose up -d
	@echo "Waiting for DB ready..."
	@until docker exec ticket-db pg_isready -U postgres -d tickets >/dev/null 2>&1 ; do \
		sleep 1 ; \
	done
	@echo "DB is ready. Applying schema & seed..."
	@docker exec -i ticket-db psql -U postgres -d tickets -f /dev/stdin < db-init/schema.sql
	go run ./main.go

stop:
	@docker compose down -v