# Detailed engineering reference

![CI](https://github.com/coreystevensdev/bondcalc/actions/workflows/ci.yml/badge.svg)
![49 tests](https://img.shields.io/badge/tests-49-brightgreen)

REST API for fixed-rate bonds with whole coupon periods: yield to maturity via Newton-Raphson, Macaulay and modified duration, and current yield. Written in Go, running on a single EC2 instance behind Caddy. [Try it](https://bondcalc.coreystevens.dev/): the page posts to the same `POST /api/v1/demo/calculate` the curl below does, with no token, capped at 30 requests a minute per caller. `/api/v1/calculate` is the same math behind a bearer token, for a client that has one.

Deploy via Terraform to EC2 (see `infra/`). No ALB and no NAT Gateway: Caddy terminates TLS on the instance itself and reverse-proxies to the Go binary on loopback, without a separate load balancer; instance and other AWS costs still apply. Spin up locally with `docker compose up`.

## Engineering at a glance

- Go REST API for yield to maturity, current yield and duration.
- Newton-Raphson solver with a 50-iteration cap and explicit non-convergence errors.
- Pure computation with no database or external runtime dependencies.
- JWT-protected API, rate-limited demo and Terraform/EC2 deployment behind Caddy TLS.

[Architecture](#architecture) · [Testing](#running-tests) · [Known limitations](#known-limitations)

## Problem

Bond pricing math is deceptively subtle: YTM has no closed-form solution for most payment schedules, and duration calculations require discounting each cash flow at the solved yield. This project exposes the computation through an API without relying on a spreadsheet.

## Solution

A pure-computation Go service. No database or external service calls for calculations. YTM solves via Newton-Raphson, but on the log of one plus the periodic yield instead of the yield itself. Every positive price has exactly one yield above -100% a period, and stepping the yield directly could end up somewhere else in two ways. The price formula has other roots below -100%, so a 5% bond with 20 payments left at 20 times its face value came back as -372% instead of -26.4%. It also blows up right at -100%, where the steps shrink to nothing and the old loop took that for an answer. The same bond with one payment left at twice its face value came back as -200% instead of -97.5%. In the log no guess can go below -100%, and the slope of the log price is minus the duration, so the last step already has the duration the API reports. The solver starts at the yield where the face value alone is worth the price. The real yield is never lower, and from below no step overshoots it, so the 50-iteration cap and the error behind it are only reached by figures too large for a float64. It stops when the present value matches the price to about one part in a trillion. Regression tests confirm that 420 bonds discount back to their prices and that a 50,000-period discount bond converges. Calculate takes the yield and both durations from one solve. Duration computes the weighted average time to each discounted cash flow, normalized to years regardless of payment frequency.

## Architecture

```mermaid
flowchart TD
    A[Client] --> B["Caddy, ports 80 and 443\nterminates TLS on the instance"]
    B --> C["Go binary, container publishes 8080 on loopback\ndistroless; 8080 also closed at the security group"]
    C --> D["POST /api/v1/demo/calculate\nno token, 30 req/min per caller"]
    C --> E["POST /api/v1/calculate\nJWT middleware (HS256)"]
    D & E --> F["Newton-Raphson YTM\n50-iteration cap"]
    D & E --> G["Duration\nweighted avg discounted cash flows"]
    F & G --> H["{current_yield, yield_to_maturity,\nmacaulay_duration_years, modified_duration_years}"]
```

TLS terminates on the instance. Caddy runs with `--network host`, binds 80 and 443, and reverse-proxies to the Go binary on `127.0.0.1:8080`, so no ALB and no ACM certificate are involved. Two independent things keep 8080 private: the container publishes it on `127.0.0.1` only, so nothing off the box can reach it even on the instance's own address, and the security group allows 80 and 443 and nothing else. The documented production configuration is designed to prevent direct external access to port 8080; local Compose publishes 8080 for development. The hostname is `bondcalc.coreystevens.dev`, an A record straight to the instance rather than a proxied one, because Caddy answers the ACME challenge itself and a proxy in front of it intercepts that. It first went up on an sslip.io hostname, which resolves any IP embedded in the name and so needs no DNS record at all; the current documented hostname is the canonical demo URL.

Two constraints that come with that arrangement. Caddy runs on the host network and dials `127.0.0.1:8080`, which docker-proxy forwards in userland, so the Go process sees the Docker bridge gateway rather than loopback. `internal/api/routes.go` therefore pins `TrustedProxies` to `127.0.0.1`, `::1` and `172.17.0.0/16`; with only loopback listed, gin discarded Caddy's `X-Forwarded-For` and keyed every HTTPS request to that one gateway address, putting all proxied traffic in a single 30/min bucket. That was found by testing the deployed service, not in a unit test, because the test simulated an address the topology does not present. Caddy automates renewal in this topology, but the repository does not demonstrate external certificate-expiry monitoring.

## Tech Stack

| Layer | Technology | Why |
|---|---|---|
| Language | Go 1.27 (CI and build; module requires 1.26) | CGO-disabled binary in a distroless image |
| HTTP | Gin 1.12.0 | HTTP routes, JSON binding and middleware |
| Auth | golang-jwt/jwt v5 | HS256 shared-secret JWT, validated in a single middleware layer |
| Build | Multi-stage Dockerfile | Builder compiles; the runtime stage is `distroless/static-debian12`; the binary does not call ECR or SSM, which are deployment-side operations. The Dockerfile does not explicitly select a nonroot user |
| Infrastructure | AWS EC2 | One t3.small, shared with five other demos; GitHub Actions deploys to it through OIDC and SSM |
| IaC | Terraform 1.9+ (runbook prerequisite) | GitHub OIDC role, ECR lifecycle policy, S3 remote state |

## Getting Started

```bash
cp .env.example .env
# set JWT_SECRET in .env, 32 characters or more

set -a; source .env; set +a   # nothing in the Go code reads .env
go mod download
go run ./cmd/server
```

Or `docker compose up`, which reads `.env` itself and defaults `JWT_SECRET` to a
development value so the demo endpoint works with no setup at all.

Generate a test JWT locally using HS256 and a development-only signing secret, with an expiration set shortly after issuance. Never paste the production secret into an online token generator.

Against the live instance, no token needed:

```bash
curl -X POST https://bondcalc.coreystevens.dev/api/v1/demo/calculate \
  -H "Content-Type: application/json" \
  -d '{
    "face_value": 1000,
    "annual_coupon_rate": 0.05,
    "coupons_per_year": 2,
    "periods_remaining": 20,
    "price": 950
  }'
```

The authenticated route takes the same body. Sign a token locally with your development `JWT_SECRET`, then:

```bash
curl -X POST http://localhost:8080/api/v1/calculate \
  -H "Authorization: Bearer <your-token>" \
  -H "Content-Type: application/json" \
  -d '{
    "face_value": 1000,
    "annual_coupon_rate": 0.05,
    "coupons_per_year": 2,
    "periods_remaining": 20,
    "price": 950
  }'
```

Response:

```json
{
  "current_yield": 0.052632,
  "yield_to_maturity": 0.056617,
  "macaulay_duration_years": 7.9273,
  "modified_duration_years": 7.709,
  "coupon_payment": 25
}
```

Yields are annualized decimals and durations are in years. An invalid request gets HTTP 400, one over 64 KB gets HTTP 413, and a bond with figures too large for a float64 gets HTTP 422.

## Running Tests

```bash
go test -v -race ./...
```

49 tests covering: at-par bonds, discount bonds, premium bonds, zero-coupon bonds, every validation bound and the sentence it returns, yields that discount back to the price across 420 bonds, prices far from face value checked against known yields, durations at a yield next to -100%, every refusal in the solver (yields too large for a float64, or too large once rounded), a readable answer for prices from 1e-320 to 1e308, the relationship invariants (YTM < coupon on premium, Macaulay > Modified), and the demo route's limiter: per-caller isolation, slots returning as they age out, a spoofed `X-Forwarded-For` from an untrusted peer failing to buy a fresh budget, a forwarded address getting its own bucket from both loopback and the docker bridge, which is what the deployed proxy actually presents and what kept every HTTPS visitor in one bucket until it was measured, idle keys being swept so the window map stays bounded, and the demo page: that the root serves HTML, that it names every request and response field the handler binds so a rename on either side cannot break the form silently, and that serving it does not spend the limiter's budget. The last three cover the server itself: a body is read to 64 KB and no further, a request that stalls gets dropped, and an idle connection stays open longer than the two minutes Caddy keeps one for.

On the December 11, 2026 PR CI run, overall statement coverage was 89.4%, with `internal/api` at 94.7% and `internal/bond` at 97.3%. CI enforces an 89% overall floor. The server entry point remains included in the total despite being uncovered. These are statement-coverage figures, not branch coverage or proof of correctness. CI also verifies the modules, checks formatting, runs `go vet`, compares the README's test count with `go test -list` and smoke-tests the built Docker image.

## Deploy

See [infra/README.md](infra/README.md) for the full Terraform + EC2 deploy runbook.

Required GitHub secrets: `AWS_ROLE_ARN`, `ECR_API_REPO`, `EC2_INSTANCE_ID`, `PRODUCTION_URL`. The deployment runbook places the JWT signing secret in SSM Parameter Store, not a GitHub secret; the instance reads it during deployment. The runbook also notes instance-size drift between Terraform and the deployed host.

## Known Limitations

- The API takes `periods_remaining` as a whole number of coupon periods, 1,200 at most, and has no concept of a settlement date, so it can only price a bond standing exactly on a coupon date. There is no accrued interest, no clean-versus-dirty price, and no day-count convention: `30/360` and actual/actual appear nowhere in the code. A bond bought between coupons needs all three, so this is a scope limit rather than a rounding one.
- JWT uses a shared HS256 secret. The middleware restricts the signing algorithm and checks token validity, but does not require an expiration, issuer or audience claim. Token issuance and lifecycle management are outside scope.
- Rate limiting covers the demo route only, and the window lives in process: a second replica would let one caller spend the limit twice over, and a restart forgets every window. The authenticated route has no rate limiter.
- One instance, no redundancy and no auto-recovery: a single EC2 host serves this and five other demos, so an instance failure is downtime needing manual intervention, and a deploy is a brief gap. An ALB across two instances is the fix, and it is not worth the cost for demo traffic.
- Certificate renewal is unmonitored: Caddy automates renewals, but the repository does not demonstrate a separate certificate-expiry alert.

## License

MIT
