# Stage 1: Build the Go binary
FROM golang:bullseye AS builder

# Set the working directory inside the container
WORKDIR /app

# Copy go.mod and go.sum first to leverage caching for dependency download
COPY go.mod go.sum ./

COPY vendor/ ./vendor/
COPY pkg/ ./pkg/
COPY internal/ ./internal/
COPY cmd/main.go ./cmd/main.go
COPY testdata/ ./testdata/
COPY receivers.json ./receivers.json

# Build the binary using vendored dependencies
RUN go build -o /app/sniffer -mod=vendor ./cmd/main.go

# Stage 2: Create a slim runtime image
FROM debian:bullseye

ENV DEBIAN_FRONTEND noninteractive

RUN apt-get update

# Install dependencies
RUN apt-get install -y ca-certificates wget gnupg
RUN wget -q -O - https://dl-ssl.google.com/linux/linux_signing_key.pub | apt-key add - \
    && echo "deb http://dl.google.com/linux/chrome/deb/ stable main" >> /etc/apt/sources.list.d/google.list
RUN apt-get update && apt-get -y install google-chrome-stable

# Create app user
RUN useradd -d /app -m -u 999 -U app_user

USER 999

# Set the working directory
WORKDIR /app

# Copy the binary from the builder stage
COPY --chown=app_user:app_user --from=builder /app/sniffer /app/sniffer
COPY --chown=app_user:app_user --from=builder /app/testdata/ /app/testdata/
COPY --chown=app_user:app_user --from=builder /app/receivers.json /app/receivers.json

# Run the binary
CMD ["/app/sniffer"]