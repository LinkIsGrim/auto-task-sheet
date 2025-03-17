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

# Build the binary using vendored dependencies
RUN go build -o sniffer ./cmd/main.go

# Stage 2: Create a slim runtime image
FROM alpine:latest

# Install ca-certificates for HTTPS requests
RUN apk add --no-cache ca-certificates

# Set the working directory
WORKDIR /app

# Copy the binary from the builder stage
COPY --from=builder /app/sniffer .

# Run the binary
CMD ["/app/sniffer"]