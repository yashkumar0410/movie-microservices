# Movie Microservices

[Go](https://go.dev) microservices that talk over gRPC. The application stores movie metadata and user ratings, and combines them into movie details.

## Services

| Service | Port | Metrics | What it does |
|---|---|---|---|
| metadata | 8081 | 8091 | Stores movie metadata (title, description, director) |
| rating | 8082 | 8092 | Stores user ratings and returns the average; can ingest ratings from Kafka |
| movie | 8083 | 8093 | Combines metadata and ratings; accepts file uploads |
| auth | 8084 | 8094 | Issues and validates JWT tokens |

```mermaid
flowchart LR
    client([Client]) -->|gRPC| movie
    client -->|gRPC| auth
    movie -->|gRPC| metadata
    movie -->|gRPC| rating
    kafka[(Kafka)] --> rating
    metadata -->|cache| redis[(Redis)]
    metadata --> mysql[(MySQL)]
    rating --> mysql
```

## Features

- gRPC APIs defined with Protocol Buffers, including a streaming upload
- Service discovery with HashiCorp Consul, or fixed addresses for local runs
- MySQL or in-memory storage
- Redis cache for movie metadata, shared by all instances; if Redis is down, requests go to the database
- Rating ingestion from Apache Kafka
- Optional TLS between services
- Retries with backoff, timeouts, rate limiting and graceful shutdown
- Distributed lock, so that one movie instance runs the background processor (the processing itself is simulated)
- Structured logs (zap), traces (OpenTelemetry and Jaeger), metrics and alerts (Prometheus)
- Unit tests, an integration test, Docker Compose, Kubernetes manifests and GitHub Actions

## Quick start (only Go needed)

You need Go 1.23.3 or newer. Data is kept in memory. Run each command in its own terminal, from the project root:

```bash
go run ./metadata/cmd -config metadata/configs/default.yaml
go run ./rating/cmd -config rating/configs/default.yaml
go run ./movie/cmd -config movie/configs/default.yaml
```

The auth service also needs a secret:

```bash
JWT_SECRET=my-dev-secret go run ./auth/cmd -config auth/configs/default.yaml
```

```powershell
$env:JWT_SECRET = "my-dev-secret"; go run ./auth/cmd -config auth/configs/default.yaml
```

## Run everything with Docker

```bash
cp .env.example .env   # then change the values
docker compose up --build
```

This also starts Consul (http://localhost:8500), Jaeger (http://localhost:16686), Prometheus (http://localhost:9090), Alertmanager (http://localhost:9093) and Grafana (http://localhost:3000). In Grafana, add Prometheus as a data source with the URL `http://prometheus:9090`.

## Call the API

Install [grpcurl](https://github.com/fullstorydev/grpcurl). The commands below are for Bash (Git Bash on Windows).

```bash
# Save a movie
grpcurl -plaintext -d '{"metadata":{"id":"1","title":"The Movie","director":"Mr. D"}}' localhost:8081 MetadataService/PutMetadata

# Rate it (1 to 5)
grpcurl -plaintext -d '{"record_id":"1","record_type":"movie","user_id":"alex","rating_value":5}' localhost:8082 RatingService/PutRating

# Get the movie with its average rating
grpcurl -plaintext -d '{"movie_id":"1"}' localhost:8083 MovieService/GetMovieDetails

# Get a token, then validate it
grpcurl -plaintext -d '{"username":"user1","password":"password"}' localhost:8084 AuthService/GetToken
grpcurl -plaintext -d '{"token":"<TOKEN>"}' localhost:8084 AuthService/ValidateToken

# Upload a file
go run ./cmd/uploadclient README.md
```

Send the sample ratings to Kafka (needs cgo and a C compiler):

```bash
go run ./cmd/ratingproducer
```

## Configuration

Each service reads a YAML file. These environment variables override it:

| Variable | Meaning | When empty |
|---|---|---|
| `CONSUL_ADDRESS` | Consul address | Fixed addresses from the YAML file |
| `ADVERTISE_HOST` | Host that other services use to reach this one | `localhost` |
| `MYSQL_DSN` | `user:password@tcp(host:3306)/movieexample` | In-memory storage |
| `REDIS_ADDRESS` | Redis cache for the metadata service, such as `localhost:6379` | MySQL data is cached inside the service |
| `REDIS_PASSWORD` | Redis password | No password |
| `KAFKA_ADDRESS` | Kafka broker | No ingestion |
| `JAEGER_URL` | Jaeger collector, such as `http://localhost:14268/api/traces` | No tracing |
| `TLS_CERT_FILE`, `TLS_KEY_FILE` | Server certificate and key | No TLS |
| `TLS_CA_FILE` | Certificate that clients trust | No TLS for outgoing calls |
| `PPROF_ADDRESS` | Profiling endpoint, such as `localhost:6060` | No profiling |
| `PROCESSOR_ENABLED` | Runs the background processor (needs Consul) | `false` |
| `UPLOAD_DIR` | Folder for uploaded files | `uploads` |
| `JWT_SECRET` | Key that signs tokens | The auth service does not start |

## Tests

```bash
go test ./...
go run ./test/integration   # needs ports 8081-8083 to be free
```

The cache test uses a built-in fake Redis. Set `REDIS_TEST_ADDRESS` to run it against a real server, as GitHub Actions does.

## Project layout

```
api/          Protocol Buffers definitions
gen/          Generated code
auth/ metadata/ movie/ rating/
  cmd/        Entry point
  configs/    Default configuration
  internal/   Handlers, controllers, repositories, gateways
  pkg/        Models and test helpers used by other services
cmd/          Kafka producer and upload client
internal/     Shared startup, configuration and gRPC helpers
pkg/          Service discovery and tracing
deploy/       Kubernetes manifests, Prometheus and Alertmanager configuration
schema/       MySQL schema
test/         Integration test
```

To regenerate `gen/` after changing an API:

```bash
protoc -I=api --go_out=. --go-grpc_out=. movie.proto auth.proto
```

## Limitations

This is a learning project, not production-ready software:

- The auth service accepts any non-empty username and password, as in the book.
- Tokens do not expire, and the other services do not check them.

## Kubernetes

The manifests in `deploy/k8s` expect locally built images (`docker build --build-arg SERVICE=movie -t movie .`), Consul installed in the `consul` namespace, and a secret named `movie-secrets` with the keys `mysql-dsn` and `jwt-secret`.

## Credits

Built while studying [Microservices with Go, Second Edition](https://github.com/PacktPublishing/Microservices-with-Go---Second-Edition) by Alexander Shuiskov (Packt). It is based on the book's example code, which is under the MIT License; see [LICENSE](LICENSE).
