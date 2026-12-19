# devops-task-api

[![CI/CD](https://github.com/TalelMejri/devops-task-api/actions/workflows/ci.yml/badge.svg)](https://github.com/TalelMejri/devops-task-api/actions/workflows/ci.yml)
[![Docker Hub](https://img.shields.io/docker/v/talelmejri/devops-task-api?label=docker%20hub&sort=date)](https://hub.docker.com/r/talelmejri/devops-task-api)

A lightweight REST API for managing tasks, written in Go and delivered with a complete DevOps toolchain: CI/CD, containers, Kubernetes, observability and security scanning.

## Features

- **REST API** in Go using only the standard library
- **CI/CD** with GitHub Actions: test, scan, build, deploy and publish
- **Docker** image of about 7 MB (distroless, non-root)
- **Kubernetes** deployment with health probes and rolling updates
- **Observability** with Prometheus, Grafana, OpenTelemetry and Jaeger
- **Security** checks: gosec, govulncheck, gitleaks, Trivy and OWASP ZAP

## Quick start

Requires Docker only.

```bash
docker run -d --name api -p 8090:8080 talelmejri/devops-task-api:latest

curl localhost:8090/health
curl -X POST localhost:8090/tasks -H "Content-Type: application/json" -d '{"title":"My first task"}'
curl localhost:8090/tasks

docker rm -f api
```

## Architecture

```mermaid
flowchart LR
    dev[Developer] -->|pull request| gh[GitHub]
    gh --> ci[GitHub Actions<br/>test · scan · build · deploy]
    ci -->|main only| hub[(Docker Hub)]
    hub --> k8s[Kubernetes<br/>2 replicas]
    k8s -->|metrics| prom[Prometheus] --> graf[Grafana]
    k8s -->|traces| jaeger[Jaeger]
```

## API

| Method | Endpoint | Description | Responses |
|---|---|---|---|
| `GET` | `/health` | Health check | `200` |
| `GET` | `/tasks` | List all tasks | `200` |
| `POST` | `/tasks` | Create a task: `{"title": "..."}` | `201`, `400` |
| `GET` | `/tasks/{id}` | Get a task | `200`, `400`, `404` |
| `DELETE` | `/tasks/{id}` | Delete a task | `204`, `400`, `404` |
| `GET` | `/metrics` | Prometheus metrics | `200` |

The title is required (1 to 200 characters). The full specification is in [openapi.yaml](openapi.yaml).

## Getting started

### Run with Go

Requires Go 1.27+.

```bash
git clone https://github.com/TalelMejri/devops-task-api.git
cd devops-task-api
go test ./...
PORT=8090 go run .
```

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8080` | HTTP port |
| `OTEL_SERVICE_NAME` | `unknown_service:task-api` | Service name in traces |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | not set | OTLP endpoint for traces, e.g. `http://jaeger:4318` |

### Run with Docker

The image uses a multi-stage build and runs on a distroless base as a non-root user (about 7 MB compressed).

```bash
docker build -t devops-task-api .
docker run -d --name task-api -p 8090:8080 devops-task-api
```

The published image is on [Docker Hub](https://hub.docker.com/r/talelmejri/devops-task-api) with the tags `latest` and `sha-<commit>`.

![Docker Hub](screenshots/dockerhub-image.png)

### Run with Docker Compose

Starts the API together with the monitoring stack.

```bash
docker compose up -d --build
```

| Service | URL |
|---|---|
| API | http://localhost:8090 |
| Grafana | http://localhost:3000/d/task-api |
| Prometheus | http://localhost:9090 |
| Jaeger | http://localhost:16686 |

Stop everything with `docker compose down`.

### Deploy to Kubernetes

Requires [kind](https://kind.sigs.k8s.io/) and kubectl.

```bash
kind create cluster --name devops
kubectl apply -f k8s/namespace.yaml
kubectl apply -f k8s/
kubectl rollout status deployment/task-api -n task-api

kubectl port-forward -n task-api svc/task-api 8092:80
curl localhost:8092/health
```

| Manifest | Content |
|---|---|
| [namespace.yaml](k8s/namespace.yaml) | `task-api` namespace |
| [configmap.yaml](k8s/configmap.yaml) | Application settings |
| [deployment.yaml](k8s/deployment.yaml) | 2 replicas, rolling updates, health probes, resource limits, hardened security context |
| [service.yaml](k8s/service.yaml) | ClusterIP service on port 80 |

Remove the cluster with `kind delete cluster --name devops`.

## CI/CD pipeline

The pipeline in [.github/workflows/ci.yml](.github/workflows/ci.yml) runs on every pull request and every push to `main`.

| Stage | Description |
|---|---|
| Test | `gofmt`, `go vet`, unit tests with the race detector |
| SAST | gosec, govulncheck and gitleaks |
| Build | Docker image build and Trivy scan |
| Deploy | Deploys to a kind cluster, runs smoke tests and an OWASP ZAP scan |
| Publish | Pushes the image to Docker Hub (`main` only) |

Docker Hub credentials are stored as GitHub secrets. Scan reports are attached to each run; a sample is in [evidence/ci/](evidence/ci/).

![Pipeline](screenshots/github-actions-pipeline.png)

## Observability

- **Metrics:** `http_requests_total` and `http_request_duration_seconds`, shown in a provisioned Grafana dashboard
- **Logs:** structured JSON, one line per request, including a `trace_id`
- **Traces:** one OpenTelemetry span per request, exported to Jaeger

| Grafana dashboard | Jaeger traces |
|---|---|
| ![Grafana](screenshots/grafana-dashboard.png) | ![Jaeger](screenshots/jaeger-traces.png) |

Prometheus scrapes the API every 5 seconds:

![Prometheus targets](screenshots/prometheus-targets.png)

## Security

| Check | Tool | Result |
|---|---|---|
| Source code | gosec | No issues |
| Dependencies | govulncheck | 1 vulnerability found and fixed |
| Secrets | gitleaks | No leaks |
| Container image | Trivy | No high or critical vulnerabilities |
| Running API | OWASP ZAP | 120 passed, 0 warnings, 0 failures |

The container runs as a non-root user on a read-only filesystem with all Linux capabilities dropped.

![OWASP ZAP report](screenshots/zap-dast-report.png)

## Project structure

```
.
├── main.go              # API handlers and server
├── telemetry.go         # metrics, logs and tracing
├── main_test.go         # unit tests
├── Dockerfile           # multi-stage build
├── docker-compose.yml   # API + monitoring stack
├── k8s/                 # Kubernetes manifests
├── observability/       # Prometheus and Grafana configuration
├── openapi.yaml         # API specification
├── evidence/            # CI reports and sample output
└── screenshots/         # images used in this README
```

## Roadmap

- Persist tasks in PostgreSQL (currently in memory)
- Add authentication
- Run the monitoring stack inside Kubernetes, with alerting
- Add autoscaling, a Helm chart and GitOps with Argo CD
