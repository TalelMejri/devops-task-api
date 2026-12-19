# devops-task-api

[![CI/CD](https://github.com/TalelMejri/devops-task-api/actions/workflows/ci.yml/badge.svg)](https://github.com/TalelMejri/devops-task-api/actions/workflows/ci.yml)
[![Docker Hub](https://img.shields.io/docker/v/talelmejri/devops-task-api?label=docker%20hub&sort=date)](https://hub.docker.com/r/talelmejri/devops-task-api)

A small Go REST API for managing tasks, built end to end with DevOps practices: Git/GitHub workflow, CI/CD with GitHub Actions, Docker, Kubernetes (kind), observability (Prometheus, Grafana, OpenTelemetry, Jaeger) and security scanning (SAST + DAST).

| | |
|---|---|
| **Source** | https://github.com/TalelMejri/devops-task-api |
| **Docker image** | [`talelmejri/devops-task-api`](https://hub.docker.com/r/talelmejri/devops-task-api) |
| **Pipeline** | [GitHub Actions runs](https://github.com/TalelMejri/devops-task-api/actions) |
| **Task board** | [GitHub Project](https://github.com/users/TalelMejri/projects/3) |
| **API spec** | [docs/openapi.yaml](docs/openapi.yaml) |
| **Report** | [docs/report/report.pdf](docs/report/report.pdf) (LaTeX source: [report.tex](docs/report/report.tex)) |
| **Presentation** | [docs/presentation.pptx](docs/presentation.pptx) |
| **Architecture diagram** | [docs/architecture.png](docs/architecture.png) |

## Quick start (2 minutes)
Needs only Docker. Run the published image and try the API:
```bash
docker run -d --name api -p 8090:8080 talelmejri/devops-task-api:latest
curl localhost:8090/health                     # {"status":"ok"}
curl -X POST localhost:8090/tasks -H "Content-Type: application/json" -d '{"title":"My first task"}'
curl localhost:8090/tasks                      # list of tasks
curl -i localhost:8090/tasks/abc               # 400: id must be a number
docker logs api                                # one JSON log line per request
docker stop api && docker rm api
```
For the full stack with Grafana, Prometheus and Jaeger, see [Docker Compose](#docker-compose-api--observability-stack). For the Kubernetes deployment, see [Kubernetes (kind)](#kubernetes-kind).

## Table of contents
0. [Quick start](#quick-start-2-minutes)
1. [Architecture](#architecture)
2. [Tech stack](#tech-stack)
3. [Git workflow](#git-workflow)
4. [API](#api)
5. [Run locally (Go)](#run-locally-go)
6. [Docker](#docker)
7. [Docker Compose (API + observability stack)](#docker-compose-api--observability-stack)
8. [Kubernetes (kind)](#kubernetes-kind)
9. [CI/CD pipeline](#cicd-pipeline)
10. [Observability](#observability)
11. [Security](#security)
12. [Project structure](#project-structure)
13. [Limitations and next steps](#limitations-and-next-steps)
14. [Troubleshooting](#troubleshooting)

## Architecture

```mermaid
flowchart LR
    dev[Developer] -->|feature branch + PR| gh[GitHub]
    gh -->|push / pull_request event| ci

    subgraph ci[GitHub Actions]
        direction LR
        test[Lint & test] --> build
        sast[SAST: gosec, govulncheck, gitleaks] --> build
        build[Build image + Trivy] --> deploy[Deploy to kind + smoke tests]
        deploy --> dast[DAST: OWASP ZAP]
        dast -->|main only| publish[Push to Docker Hub]
    end

    publish --> hub[(Docker Hub)]
    hub -->|docker pull| k8s

    subgraph k8s[Kubernetes cluster - kind]
        svc[Service task-api] --> p1[Pod]
        svc --> p2[Pod]
    end

    p1 & p2 -->|/metrics scrape| prom[Prometheus] --> graf[Grafana]
    p1 & p2 -->|OTLP traces| jaeger[Jaeger]
    p1 & p2 -->|JSON logs on stdout| logs[kubectl logs]
```

## Tech stack

| Area | Tool | Why |
|---|---|---|
| Language | Go 1.27 (standard library router) | Single static binary, tiny container, no framework needed |
| Version control | Git, GitHub Issues, Pull Requests, Projects | One issue and one PR per task |
| CI/CD | GitHub Actions | Built into GitHub, no server to maintain |
| Container | Docker (multi-stage, distroless, non-root) | ~7 MB compressed (~16 MB unpacked), no shell |
| Registry | Docker Hub | Public image used by Kubernetes |
| Orchestration | Kubernetes with kind | Local cluster that runs inside Docker |
| Metrics | Prometheus client + Prometheus + Grafana | Request count and latency histogram |
| Logs | `log/slog` JSON handler | Structured logs with `trace_id` |
| Tracing | OpenTelemetry + Jaeger | One span per request, W3C trace context |
| SAST | gosec, govulncheck, gitleaks | Code bugs, vulnerable dependencies, leaked secrets |
| Image scan | Trivy | OS and Go binary vulnerabilities |
| DAST | OWASP ZAP (API scan) | Attacks the deployed API using the OpenAPI spec |

## Git workflow

Each task of the project followed the same loop:

1. A **GitHub Issue** describes the task, and the issue sits on the [project board](https://github.com/users/TalelMejri/projects/3).
2. A short-lived **feature branch** per issue (`feat/rest-api`, `feat/docker`, `feat/observability`, `feat/kubernetes`, `feat/cicd-security`, `docs/readme`, `docs/report`).
3. Commits follow **Conventional Commits** (`feat:`, `fix:`, `ci:`, `docs:`, `chore:`).
4. A **pull request** uses the [PR template](.github/pull_request_template.md) and contains `Closes #n`, so the issue closes automatically on merge.
5. The CI pipeline must be green before a PR is merged into `main`. PRs are merged with a merge commit, so the history shows every feature branch.

```bash
git switch -c feat/my-change
git add . && git commit -m "feat: describe the change"
git push -u origin feat/my-change
gh pr create --fill
```

## API

| Method | Path | Description | Success | Errors |
|---|---|---|---|---|
| `GET` | `/health` | Health check (used by Kubernetes probes) | `200` | |
| `GET` | `/tasks` | List all tasks, sorted by id | `200` | |
| `POST` | `/tasks` | Create a task `{"title": "..."}` | `201` | `400` invalid JSON or title |
| `GET` | `/tasks/{id}` | Get one task | `200` | `400` bad id, `404` |
| `DELETE` | `/tasks/{id}` | Delete a task | `204` | `400` bad id, `404` |
| `GET` | `/metrics` | Prometheus metrics | `200` | |

Rules: `title` is required, trimmed, 1 to 200 characters. Request bodies are limited to 1 MiB. Tasks are kept in memory (see [limitations](#limitations-and-next-steps)).

### Examples

```bash
# Create
curl -X POST localhost:8090/tasks -H 'Content-Type: application/json' -d '{"title":"learn docker"}'
# {"id":1,"title":"learn docker","done":false}

# List
curl localhost:8090/tasks
# [{"id":1,"title":"learn docker","done":false}]

# Get one / not found
curl localhost:8090/tasks/1
curl -i localhost:8090/tasks/99        # HTTP/1.1 404 Not Found  {"error":"task not found"}

# Validation error
curl -i localhost:8090/tasks/abc       # HTTP/1.1 400 Bad Request {"error":"id must be a positive integer"}

# Delete
curl -i -X DELETE localhost:8090/tasks/1   # HTTP/1.1 204 No Content
```

> On Windows PowerShell 5.1, `curl.exe` loses the inner quotes of JSON bodies. Use Git Bash, or `-d '@body.json'`.

## Run locally (Go)

Requirements: Go 1.27+.

```bash
git clone https://github.com/TalelMejri/devops-task-api.git
cd devops-task-api
go test ./... -cover          # run the unit tests
PORT=8090 go run .            # start the API on http://localhost:8090
```

Configuration is done with environment variables:

| Variable | Default | Purpose |
|---|---|---|
| `PORT` | `8080` | HTTP port |
| `OTEL_SERVICE_NAME` | `unknown_service:task-api` | Service name shown in traces |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | *(unset)* | If set (e.g. `http://jaeger:4318`), traces are exported to this OTLP collector |

## Docker

```bash
# Build the image (multi-stage: compile with golang:1.27-alpine, run on distroless)
docker build -t talelmejri/devops-task-api:local .

# Run it: host port 8090 -> container port 8080
docker run -d --name task-api -p 8090:8080 talelmejri/devops-task-api:local
docker ps                      # is it running?
docker logs task-api           # JSON logs
docker stop task-api && docker rm task-api

# Or use the published image
docker pull talelmejri/devops-task-api:latest
```

Image properties: ~7 MB compressed on Docker Hub (~16 MB unpacked), static binary, runs as UID 65532 (non-root), no shell or package manager (`docker exec task-api sh` fails by design).

## Docker Compose (API + observability stack)

```bash
docker compose up -d --build
docker compose ps
docker compose down            # stop and remove everything
```

| Service | URL | Purpose |
|---|---|---|
| API | http://localhost:8090 | The task API |
| Grafana | http://localhost:3000/d/task-api | Dashboard (anonymous viewer access, local only) |
| Prometheus | http://localhost:9090 | Metrics storage, scrapes `api:8080/metrics` every 5 s |
| Jaeger | http://localhost:16686 | Traces of service `task-api` |

The Grafana data source and dashboard are provisioned from [`observability/`](observability/), so nothing has to be clicked by hand.

## Kubernetes (kind)

Requirements: Docker, [kind](https://kind.sigs.k8s.io/), kubectl.

```bash
kind create cluster --name devops
kubectl apply -f k8s/namespace.yaml
kubectl apply -f k8s/
kubectl rollout status deployment/task-api -n task-api
kubectl get all -n task-api

# Access the service from your machine
kubectl port-forward -n task-api svc/task-api 8092:80
curl localhost:8092/health
```

| Manifest | Content |
|---|---|
| [`namespace.yaml`](k8s/namespace.yaml) | Namespace `task-api` |
| [`configmap.yaml`](k8s/configmap.yaml) | `PORT`, `OTEL_SERVICE_NAME` |
| [`deployment.yaml`](k8s/deployment.yaml) | 2 replicas, rolling update (`maxUnavailable: 0`), readiness + liveness probes, CPU/memory requests and limits, non-root, read-only filesystem, all capabilities dropped |
| [`service.yaml`](k8s/service.yaml) | ClusterIP service, port 80 -> container port 8080 |

Useful operations (output recorded in [`docs/evidence/kubernetes-demo.txt`](docs/evidence/kubernetes-demo.txt)):

```bash
kubectl scale deployment/task-api -n task-api --replicas=3                        # scaling
kubectl delete pod -n task-api <pod-name>                                          # self-healing
kubectl set image deployment/task-api -n task-api task-api=talelmejri/devops-task-api:0.1.0   # rolling update
kubectl rollout undo deployment/task-api -n task-api                               # rollback
kubectl logs -n task-api -l app=task-api --prefix                                  # logs of all pods
```

Clean up: `kind delete cluster --name devops`.

## CI/CD pipeline

Defined in [`.github/workflows/ci.yml`](.github/workflows/ci.yml). It runs on every pull request, on every push to `main` and manually.

```
 test ─┐
       ├─► build image + Trivy ─► deploy to kind + smoke tests + OWASP ZAP ─► publish to Docker Hub
 sast ─┘                                                                       (main only)
```

| Job | What it does |
|---|---|
| **Lint & test** | `gofmt`, `go vet`, `go test -race` with coverage, rule `main.go < 150 lines` |
| **SAST** | `gosec` (results uploaded to GitHub code scanning), `govulncheck`, `gitleaks` on the full history |
| **Build** | `docker build`, Trivy scan of HIGH/CRITICAL vulnerabilities, image saved as an artifact |
| **Deploy & DAST** | Creates a kind cluster, deploys `k8s/` with the new image, runs curl smoke tests, then an OWASP ZAP API scan |
| **Publish** | Only on `main` and only if every job passed: pushes `sha-<commit>` and `latest` to Docker Hub |

Secrets: `DOCKERHUB_TOKEN` is a GitHub Actions secret and `DOCKERHUB_USERNAME` a repository variable. No credentials are stored in the repository.

Reports (ZAP HTML/JSON, Trivy, gosec SARIF, kubectl output, pod logs) are attached to every run as artifacts. A copy from a `main` run is in [`docs/evidence/ci/`](docs/evidence/ci/).

## Observability

**Metrics** (`GET /metrics`):

| Metric | Type | Labels |
|---|---|---|
| `http_requests_total` | Counter | `method`, `route`, `status` |
| `http_request_duration_seconds` | Histogram | `method`, `route` |

Labels use the route pattern (`GET /tasks/{id}`) and not the raw path, to keep the number of time series small. Example PromQL used in the dashboard:

```promql
sum by (route) (rate(http_requests_total[1m]))                                             # request rate
histogram_quantile(0.95, sum by (le, route) (rate(http_request_duration_seconds_bucket[1m])))  # p95 latency
sum(rate(http_requests_total{status=~"4..|5.."}[1m])) / sum(rate(http_requests_total[1m]))   # error ratio
```

**Logs**: one JSON line per request, and a `WARN` line for each client error, both with the same `trace_id`:

```json
{"time":"2026-12-19T15:16:41.407Z","level":"WARN","msg":"request error","method":"GET","path":"/tasks/999","status":404,"error":"task not found","trace_id":"dc1540680ec882e0079d11bfc8f3dd15"}
{"time":"2026-12-19T15:16:41.407Z","level":"INFO","msg":"request","method":"GET","path":"/tasks/999","route":"GET /tasks/{id}","status":404,"duration_ms":0,"trace_id":"dc1540680ec882e0079d11bfc8f3dd15"}
```

**Traces**: the `otelhttp` middleware creates a span per request, named after the route. Incoming W3C `traceparent` headers are continued. Spans are exported to Jaeger over OTLP/HTTP when `OTEL_EXPORTER_OTLP_ENDPOINT` is set.

| Grafana dashboard | Jaeger traces |
|---|---|
| ![Grafana](docs/screenshots/grafana-dashboard.png) | ![Jaeger](docs/screenshots/jaeger-traces.png) |

## Security

| Check | Tool | Result |
|---|---|---|
| Code (SAST) | gosec | 0 issues |
| Dependencies | govulncheck | Found **GO-2026-7051** in `golang.org/x/net` v0.63.0, fixed by upgrading to v0.64.0 |
| Secrets | gitleaks | No leaks in the git history |
| Image | Trivy | 0 HIGH/CRITICAL (Debian base and Go binary) |
| Running API (DAST) | OWASP ZAP API scan | First run: 2 warnings (missing `X-Content-Type-Options` and `Cross-Origin-Resource-Policy`). After adding a security-headers middleware: **120 PASS, 0 WARN, 0 FAIL** |

Hardening in place: request header timeout (Slowloris), 1 MiB body limit, input validation, non-root distroless image, read-only root filesystem, dropped Linux capabilities, no service-account token, secrets only in GitHub Secrets.

| GitHub Actions run | ZAP report |
|---|---|
| ![Pipeline](docs/screenshots/github-actions-pipeline.png) | ![ZAP](docs/screenshots/zap-dast-report.png) |

## Project structure

```
.
├── main.go                 # API: store, handlers, router, server (< 150 lines)
├── telemetry.go            # metrics, request logs, tracing
├── main_test.go            # unit tests (httptest)
├── Dockerfile              # multi-stage build, distroless runtime
├── docker-compose.yml      # API + Prometheus + Grafana + Jaeger
├── k8s/                    # Kubernetes manifests
├── observability/          # Prometheus config, Grafana provisioning and dashboard
├── .github/workflows/      # CI/CD pipeline
└── docs/                   # OpenAPI spec, screenshots, evidence, report, presentation
```

## Limitations and next steps

| Limitation | Next step |
|---|---|
| Tasks are stored in memory: data is lost on restart and each replica has its own list | Store tasks in PostgreSQL |
| No authentication on the API | Add API keys or OAuth2 before any real use |
| Prometheus, Grafana and Jaeger run only in Docker Compose, not in the cluster | Install them in Kubernetes and add alert rules (Alertmanager) |
| Fixed number of replicas | HorizontalPodAutoscaler based on CPU or request rate |
| Plain manifests applied with `kubectl` on a local kind cluster | Helm chart, GitOps with Argo CD, a managed cloud cluster |

## Troubleshooting

| Problem | Cause / fix |
|---|---|
| `bind: Only one usage of each socket address` | Port already used (here an Oracle database used 8080). Set `PORT=8090` or map another host port. |
| Pod stuck in `CreateContainerConfigError: image has non-numeric user` | `runAsNonRoot` needs a numeric UID. The image uses `USER 65532:65532`. |
| `docker exec ... sh` fails | Expected: the distroless image has no shell. Use `kubectl logs` / `docker logs`. |
| Different task lists between requests in Kubernetes | Tasks are stored in memory, so each replica has its own data. A shared database is needed for real use. |
| `git push` rejected for `.github/workflows/ci.yml` | The GitHub token needs the `workflow` scope: `gh auth refresh -s workflow`. |
| Grafana panels empty | Send a few requests and wait one scrape interval (5 s); check http://localhost:9090/targets. |

## Author

**Talel Mejri** — individual DevOps course project.
