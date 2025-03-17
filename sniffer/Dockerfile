# Stage 1: Build the Go binary
FROM golang:bullseye AS builder

# Set the working directory inside the container
WORKDIR /app

# Copy go.mod and go.sum first to leverage caching for dependency download
COPY go.mod go.sum ./

# Download dependencies and vendor them inside the container
RUN go mod download && go mod vendor

COPY vendor/ ./vendor/
COPY pkg/ ./pkg/
COPY internal/ ./internal/
COPY cmd/main.go ./cmd/main.go
COPY testdata/ ./testdata/

# Build the binary using vendored dependencies
RUN CC=$(which musl-gcc) go build --ldflags '-w -linkmode external -extldflags "-static"' -o /app/sniffer -mod=vendor ./cmd/main.go

# Stage 2: Create a slim runtime image
FROM alpine:latest

# Install ca-certificates for HTTPS requests
RUN apk add --no-cache ca-certificates

# Set the working directory
WORKDIR /app

# Copy the binary from the builder stage
COPY --chown=1000:1000 --from=builder /app/sniffer /app/sniffer
COPY --chown=1000:1000 --from=builder /app/testdata/ /app/testdata/

# Set executable permissions for the binary
RUN chmod +x /app/sniffer

# Run the binary
CMD ["/app/sniffer"]