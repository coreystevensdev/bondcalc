# BondCalc

[![CI](https://github.com/coreystevensdev/bondcalc/actions/workflows/ci.yml/badge.svg)](https://github.com/coreystevensdev/bondcalc/actions/workflows/ci.yml)
![42 tests](https://img.shields.io/badge/tests-42-brightgreen)

Enter a bond's price and terms, and BondCalc works out the yearly return you would earn by holding it to the end, and how much its price would move if interest rates changed.

**[Try the live demo](https://bondcalc.coreystevens.dev/)**

Built with Go, Gin, Docker, Terraform, AWS EC2 and Caddy.

![BondCalc's page. The bond's terms are on the left: $1,000 face value, 5% coupon, $950 price, two payments a year and 20 payments left. The result on the right is a 5.6617% yield to maturity.](docs/demo.png)

> [!NOTE]
> The bond in the picture costs $950, pays $25 twice a year for ten years, then pays back $1,000. That works out to 5.66% a year, the way bond yields are usually quoted. If interest rates rose by one point, its price would fall by a little over 7%.

## Problem

A bond pays fixed amounts on fixed dates, but its price keeps changing. To compare two bonds you need the yearly return each one gives if you hold it to the end. For most bonds no formula gives that number directly. A spreadsheet can find it, but other programs can't easily ask a spreadsheet.

## Solution

BondCalc does the math on a server, so its own page or another program can ask for it and get the answer back as data. It guesses the return, works out the price that guess would give, then corrects the guess until the two prices match. If the guesses never settle, it returns an error.

## Architecture

```mermaid
---
config:
  flowchart:
    wrappingWidth: 280
---
flowchart TB
    B["Browser or another program"] --> C["Caddy handles HTTPS"]
    C --> D["Demo route, open<br/>30 requests a minute each"]
    C --> E["Main route<br/>needs a signed token"]
    D --> S["Solve for the yearly return, then<br/>how much the price moves with rates"]
    E --> S
    S --> J["JSON answer"]
```

Both routes run the same calculation. There is no database, because everything needed is in the request.

## Tech stack

| Layer | Technology | Why |
| --- | --- | --- |
| Service | Go and Gin | Compiles to a single program, so the container needs no shell or package manager |
| Math | Newton-Raphson, written by hand | Each guess is corrected by how far off the last one was. It stops after 200 tries instead of looping forever |
| Access | Signed tokens (JWT) | A caller can be checked without storing any users |
| HTTPS | Caddy | Gets and renews certificates on the same server, so there is no load balancer to pay for |
| Hosting | AWS EC2 and Terraform | The setup is written as code, so it can be read and reviewed. The live server was later resized by hand |
| Deploys | GitHub Actions with OIDC | Each deploy gets short-lived AWS access, so no AWS keys are stored in GitHub |

## Getting started

```bash
git clone https://github.com/coreystevensdev/bondcalc.git
cd bondcalc
docker compose up --build   # then open http://localhost:8080
```

Or ask for the same bond from a terminal:

```bash
curl -X POST http://localhost:8080/api/v1/demo/calculate \
  -H 'Content-Type: application/json' \
  -d '{"face_value":1000,"annual_coupon_rate":0.05,"coupons_per_year":2,"periods_remaining":20,"price":950}'
```

| Route | What it does |
| --- | --- |
| `POST /api/v1/demo/calculate` | The calculation, open to anyone |
| `POST /api/v1/calculate` | The same calculation, for a caller with a signed token. BondCalc doesn't hand out tokens |
| `GET /health` | Says whether the service is up |

## Testing

42 tests covering: bonds priced above, below and at face value, bad input, prices it can't solve, tokens, the request limit and the demo page.

CI runs them with Go's race detector and requires at least 89% statement coverage.

## Known limitations

- It only handles a bond bought on a payment date. Between dates, a buyer also owes accrued interest, which BondCalc leaves out.
- Extreme prices go wrong. For a 5% ten-year bond with a $1,000 face value, a price of $100,000 returns an error, and $20,000 returns an impossible yield of -372%.
- The request limit covers only the demo route and is counted inside one process. The main route has no limit.
- One server runs this and five other demos, so if it goes down, BondCalc does too.

[The full list](README-engineering-reference.md#known-limitations) also covers tokens and certificate renewal.

## Documentation

- [Engineering reference](README-engineering-reference.md): the math, routes and network setup
- [Deployment guide](infra/README.md): building the server with Terraform

## License

[MIT](LICENSE)
