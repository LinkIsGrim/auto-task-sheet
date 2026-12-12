# Development tasks. Tests need a Postgres; `make test` starts one in a
# container (podman or docker) on port 55432 if it isn't running yet.

ENGINE   ?= $(shell command -v podman 2>/dev/null || command -v docker)
PG_NAME  ?= ats-pg
PG_PORT  ?= 55432
TEST_DB  ?= postgres://ats:ats@localhost:$(PG_PORT)/ats
COVER    ?= coverage.out
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: build test cover pg pg-stop vet fmt

build:
	go build -ldflags "-X github.com/linkisgrim/auto-task-sheet/internal/cli.Version=$(VERSION)" -o bin/ats ./cmd/ats

pg:
	@$(ENGINE) container exists $(PG_NAME) 2>/dev/null || $(ENGINE) ps --format '{{.Names}}' | grep -qx $(PG_NAME) || \
		$(ENGINE) run -d --rm --name $(PG_NAME) -e POSTGRES_USER=ats -e POSTGRES_PASSWORD=ats -e POSTGRES_DB=ats \
		-p $(PG_PORT):5432 docker.io/library/postgres:17-alpine
	@until $(ENGINE) exec $(PG_NAME) pg_isready -U ats >/dev/null 2>&1; do sleep 0.5; done

pg-stop:
	-$(ENGINE) stop $(PG_NAME)

vet:
	go vet ./...

fmt:
	gofmt -w .

test: pg vet
	ATS_TEST_DATABASE_URL=$(TEST_DB) go test -race ./...

cover: pg
	ATS_TEST_DATABASE_URL=$(TEST_DB) go test -race -coverpkg=./internal/... -coverprofile=$(COVER) ./...
	go tool cover -func=$(COVER) | tail -1
