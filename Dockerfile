# syntax=docker/dockerfile:1

# ---- Stage 1: build the Go binary (big image with the compiler) ----
FROM golang:1.27-alpine AS build
WORKDIR /src
# Copy dependency files first: this layer is cached until go.mod/go.sum change.
COPY go.mod go.sum* ./
RUN go mod download
COPY *.go ./
# CGO_ENABLED=0 -> static binary that runs without any C library.
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/task-api .

# ---- Stage 2: tiny runtime image (no shell, no package manager) ----
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/task-api /task-api
ENV PORT=8080
EXPOSE 8080
# Run as an unprivileged user, never as root (65532 = distroless "nonroot";
# numeric so Kubernetes runAsNonRoot can verify it).
USER 65532:65532
ENTRYPOINT ["/task-api"]
