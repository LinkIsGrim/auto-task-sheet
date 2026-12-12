# One image for every subcommand: Cloud Run Job runs `ats poll`, the Cloud
# Run service runs `ats serve`.
FROM docker.io/library/golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X github.com/linkisgrim/auto-task-sheet/internal/cli.Version=${VERSION}" \
    -o /ats ./cmd/ats

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /ats /ats
COPY config /config
ENV ATS_CONFIG=/config/liberato-2027.yaml
ENTRYPOINT ["/ats"]
