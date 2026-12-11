# bondcalc

![CI](https://github.com/coreystevensdev/bondcalc/actions/workflows/ci.yml/badge.svg)
![42 tests](https://img.shields.io/badge/tests-42-brightgreen)

bondcalc is a Go REST API for calculating bond yield to maturity, current yield, Macaulay duration and modified duration. It uses a Newton-Raphson solver with a 200-iteration limit and returns an explicit error if the calculation fails to converge.

[Live demo](https://bondcalc.coreystevens.dev/)

## Features

- Fixed-income calculations for coupon-date settlement.
- Pure computation without a database or external service calls.
- JWT-protected calculation endpoint and public demo limited to 30 requests per minute per caller.
- Docker deployment on AWS EC2 with Caddy TLS termination.

## Architecture

```mermaid
flowchart TD
    A[Client] --> B["Caddy, ports 80 and 443\nterminates TLS on the instance"]
    B --> C["Go binary, container publishes 8080 on loopback\ndistroless; 8080 also closed at the security group"]
    C --> D["POST /api/v1/demo/calculate\nno token, 30 req/min per caller"]
    C --> E["POST /api/v1/calculate\nJWT middleware (HS256)"]
    D & E --> F["Newton-Raphson YTM\n200-iteration cap"]
    D & E --> G["Duration\nweighted avg discounted cash flows"]
    F & G --> H["{current_yield, yield_to_maturity,\nmacaulay_duration_years, modified_duration_years}"]
```

Caddy forwards HTTPS requests to the Go service on loopback port 8080. The container binding and security group restrict external access to that port. Gin trusts the configured loopback and Docker bridge proxy ranges for client IP handling.

## Tech Stack

| Layer | Technology |
| --- | --- |
| Language | Go |
| HTTP | Gin |
| Authentication | golang-jwt/jwt v5, HS256 |
| Build | Multi-stage Docker, distroless runtime |
| Infrastructure | AWS EC2, ECR, SSM, Caddy |
| Provisioning | Terraform, GitHub Actions OIDC |

## Getting Started

```bash
cp .env.example .env
# set JWT_SECRET in .env, 32 characters or more

set -a; source .env; set +a   # nothing in the Go code reads .env
go mod tidy
go run ./cmd/server
```

Or `docker compose up`, which reads `.env` itself and defaults `JWT_SECRET` to a
development value so the demo endpoint works with no setup at all.

Example claims for a locally signed HS256 test JWT (use a development secret only):

```json
{
  "sub": "test",
  "exp": 9999999999
}
```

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

The authenticated route takes the same body. Sign a token with your `JWT_SECRET`, then:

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

## Running Tests

```bash
go test -v -race ./...
```

The repository reports 42 tests covering premium, discount, par and zero-coupon bonds, input validation, solver non-convergence, rate limiting, trusted proxy handling and the demo page.

| Coverage | December 1, 2026 |
| --- | ---: |
| Overall statement coverage | 84.0% |
| API package | 94.7% |
| Bond package | 85.3% |

CI enforces an overall statement coverage floor of 83%.

## Deploy

See [infra/README.md](infra/README.md) for the full Terraform + EC2 deploy runbook.

Required GitHub secrets: `AWS_ROLE_ARN`, `ECR_API_REPO`, `EC2_INSTANCE_ID`, `PRODUCTION_URL`. The JWT signing secret lives in SSM Parameter Store, not in a GitHub secret; the instance reads it directly at container start.

## Known limitations

- Settlement must fall on a coupon date. Accrued interest, clean and dirty prices, and day-count conventions are outside scope.
- Extreme premium prices may cause the solver to return a non-convergence error. Negative yields are supported.
- HS256 uses a shared signing secret.
- Demo rate limits are process-local; the authenticated route is not rate-limited.
- The single EC2 instance has no redundancy or automatic recovery.
- Certificate renewal is not monitored.

## Documentation

[Detailed engineering reference](README-engineering-reference.md)

## License

MIT
