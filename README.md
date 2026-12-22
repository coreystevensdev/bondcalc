# BondCalc

[![CI](https://github.com/coreystevensdev/bondcalc/actions/workflows/ci.yml/badge.svg)](https://github.com/coreystevensdev/bondcalc/actions/workflows/ci.yml)
![42 tests](https://img.shields.io/badge/tests-42-brightgreen)

BondCalc is a Go REST API for fixed-rate bond yield and duration calculations. It implements Newton-Raphson yield-to-maturity (YTM) solving, current yield, Macaulay duration and modified duration without a database or external calculation service.

**[Live demo](https://bondcalc.coreystevens.dev/)** · [Engineering reference](README-engineering-reference.md) · [Deployment runbook](infra/README.md)

## Highlights

- Newton-Raphson solver with a 200-iteration cap and explicit numerical-failure errors.
- One yield solve and one cash-flow pass for all metrics.
- Shared calculation handler for an HS256 JWT-protected endpoint and a public demo limited to 30 requests per minute per caller.
- Multi-stage Docker build, automated AWS EC2 deployment via GitHub Actions OIDC, ECR and SSM, and Caddy TLS termination.

## Architecture

```mermaid
flowchart TD
    A[Client] --> B[Caddy TLS]
    B --> C[Go / Gin service]
    C --> D[Public demo + rate limiter]
    C --> E[Authenticated API + JWT]
    D --> F[Bond calculation]
    E --> F
    F --> G[Newton-Raphson YTM]
    G --> H[Discounted cash-flow duration]
    H --> I[JSON result]
```

The production deployment is designed to expose only Caddy on ports 80 and 443, with the application bound to loopback. See the engineering reference for trusted proxy handling and deployment constraints.

**Stack:** Go (1.27 CI/build; module requires 1.26), Gin 1.12, JWT v5, Docker, Terraform, AWS EC2, ECR, SSM and Caddy.

## Quickstart

```bash
docker compose up --build
```

Open [localhost:8080](http://localhost:8080/). Local Compose supplies a development-only JWT secret. For native execution, see the engineering reference.

```bash
curl -X POST http://localhost:8080/api/v1/demo/calculate \
  -H 'Content-Type: application/json' \
  -d '{"face_value":1000,"annual_coupon_rate":0.05,"coupons_per_year":2,"periods_remaining":20,"price":950}'
```

```json
{
  "current_yield": 0.052632,
  "yield_to_maturity": 0.056617,
  "macaulay_duration_years": 7.9273,
  "modified_duration_years": 7.709,
  "coupon_payment": 25
}
```

Yield values are annualized decimals; duration is in years.

| Route | Purpose |
| --- | --- |
| `POST /api/v1/demo/calculate` | Public calculation, rate limited |
| `POST /api/v1/calculate` | Same calculation with a valid HS256 bearer token |
| `GET /health` | Liveness |
| `GET /` | Demo page |

Invalid requests return HTTP 400; calculation errors return HTTP 422.

## Testing

```bash
go test -v -race -coverprofile=/tmp/coverage.out ./...
go tool cover -func=/tmp/coverage.out
```

42 tests covering: par, premium, discount and zero-coupon bonds, validation, non-convergence, duration invariants, authentication, rate limiting, proxy handling and demo-page contracts.

| Statement coverage (December 11, 2026) | Result |
| --- | ---: |
| Overall | 89.4% |
| API package | 94.7% |
| Bond package | 97.3% |

CI enforces an 89% overall statement-coverage floor, module verification, formatting, vet, race-enabled tests, README test-count consistency and a Docker health smoke test.

## Scope and limitations

- Fixed-rate bonds settled on coupon dates only; accrued interest, clean/dirty price and day-count conventions are out of scope.
- Negative yields can converge; extreme inputs or the exact zero-yield case may fail. The solver does not guarantee convergence for every valid input.
- Demo throttling is process-local; the authenticated route is not rate-limited. The API has no upper bound on coupon periods.
- The documented deployment uses a single instance without redundancy.

See the [engineering reference](README-engineering-reference.md) for numerical methods, API examples, security considerations and deployment evidence.

[MIT License](LICENSE)
