# SaqBol — SMS fraud checker for Kazakhstan

> **Коротко по-русски.** SaqBol («Сақ бол!» — «будь осторожен») — сайт и
> Telegram-бот: присылаешь подозрительное SMS, а он отвечает: *мошенничество /
> подозрительно / безопасно*, объясняет почему и что делать — на казахском,
> русском или английском.
> Проверка в два слоя: быстрые правила + ИИ Google Gemini. Всё работает в AWS,
> инфраструктура описана в Terraform, укладывается в бесплатные лимиты.

A cloud-native AI application — a website and a **Telegram bot**: paste or forward
a suspicious SMS or messenger message and get a verdict (**fraud / suspicious / safe**), a risk score, the scam type, a
plain-language explanation and advice — in Kazakh, Russian or English.

* **Two layers:** an instant rule engine (14 rules: SMS-code requests, card data,
  "safe account", fake bank links like `kaspi-….top`, URL shorteners, urgency,
  "мама, это я с нового номера", prizes, fake fines…) + **Google Gemini**, which
  understands meaning and explains. Final risk = 0.7·AI + 0.3·rules.
* **Privacy:** phone numbers, card numbers, IIN and e-mails are masked before
  the AI call and before storage.
* **Two channels, one code path:** the web UI and the Telegram bot (webhook to
  `POST /v1/telegram`) share the same checks, cache and statistics.
* **Phone number check:** type the number that called or wrote you. SaqBol says
  what kind of number it is (a Russian or foreign number cannot be a Kazakh bank or
  the police) and how many people reported it. One report per person per number;
  numbers and reporter IPs are stored only as HMAC-SHA256 hashes.
* **Always answers:** if the AI quota is spent or Gemini is slow, the rules still give a verdict.
* **AWS, 100 % Terraform, free tier** (+ ≈ $12/month NAT instance on Free-plan credits, or $0 with `nat_mode = "none"`).

```
Browser ─► CloudFront ─┬─ /*     → S3 (static UI)
                       └─ /v1/*  → API Gateway → Lambda (Go, private subnets)
Telegram ─► webhook /v1/telegram ─┘
                                                   ├─ DynamoDB (checks, cache, stats, rate limiter)
                                                   ├─ SSM Parameter Store (Gemini key, phone pepper)
                                                   └─ NAT → Google Gemini
CloudWatch (logs, metrics, dashboard, alarms) → SNS e-mail · AWS Budgets
```

## Assignment checklist

| Requirement | Where |
|---|---|
| Cloud provider: AWS | `terraform/`, region `eu-north-1` |
| AI integration: Gemini API (free tier) | `internal/llm/gemini.go`, `internal/detector/detector.go` |
| All resources in Terraform | `terraform/` — 7 reusable modules, ≈ 55 resources |
| ≥ 4 cloud services | 10: CloudFront, S3, API Gateway, Lambda, DynamoDB, VPC/EC2 (NAT), SSM, IAM, CloudWatch, SNS/Budgets |
| Networking: VPC, subnets, security groups | `terraform/modules/network` |
| Compute / storage | Lambda · DynamoDB + S3 |
| Working model inference | `POST /v1/check` → Gemini |
| Access control (IAM) | least-privilege policy in `terraform/main.tf` |
| Environment-specific configs | `terraform/environments/{dev,prod}.tfvars` |
| State management | `terraform/bootstrap` (S3 state bucket) + per-env backend keys, S3 lock file |
| Architecture, flows, data flow, security | [`docs/architecture.md`](docs/architecture.md) |
| Deployment instructions | [`docs/setup-guide.md`](docs/setup-guide.md) |
| Cost analysis, monitoring, troubleshooting | [`docs/operations.md`](docs/operations.md) |
| 10-minute demo + Q&A | [`docs/demo-script.md`](docs/demo-script.md) |
| `src/` (application code, scripts) | Go layout: `cmd/` + `internal/`; scripts in `scripts/` |

## Repository layout

```
.
├── terraform/
│   ├── main.tf  variables.tf  outputs.tf  versions.tf  backend.tf
│   ├── environments/   dev.tfvars, prod.tfvars, *.backend.hcl.example
│   ├── bootstrap/      remote-state bucket (run once)
│   └── modules/        network · data · secrets · lambda_function · api · frontend · observability
├── cmd/
│   ├── api/            AWS Lambda entry point
│   ├── devserver/      same API + UI on localhost
│   ├── telegrambot/    Telegram bot on localhost (long polling)
│   └── eval/           quality evaluation on the test set
├── internal/
│   ├── detector/       masking, rule engine, Gemini prompt, hybrid scoring
│   ├── app/            HTTP routes (shared by Lambda and dev server)
│   ├── telegram/       Telegram updates → checks → localized replies
│   ├── phone/          phone number parsing, kind of number, keyed hashing, verdict
│   ├── store/          DynamoDB single-table storage (+ in-memory version)
│   ├── llm/            Gemini REST client
│   ├── ratelimit/      distributed rate limiter on DynamoDB
│   └── lang/, metrics/
├── web/                index.html, app.js, styles.css
├── data/testset.jsonl  48 labeled messages (KK/RU/EN, fraud/legit)
├── scripts/            deploy.sh, set-secrets.sh, seed-demo-phone.sh, telegram-webhook.sh, smoke-test.sh, build_testset.py
└── docs/
```

## Quick start

```bash
make test         # unit tests
make run          # http://localhost:8080 (demo model, no key needed)
make eval         # quality table
make bot          # Telegram bot on this computer (needs TELEGRAM_BOT_TOKEN)

# AWS — details in docs/setup-guide.md
(cd terraform/bootstrap && terraform init && terraform apply)
cp terraform/environments/dev.backend.hcl.example terraform/environments/dev.backend.hcl   # set the bucket
./scripts/deploy.sh dev
./scripts/set-secrets.sh
./scripts/smoke-test.sh
./scripts/telegram-webhook.sh     # connect the Telegram bot to the cloud API
```

## API

| Method & path | Description |
|---|---|
| `POST /v1/check` `{"text": "..."}` | check a message → `{id, cached, result}` |
| `GET /v1/checks/{id}` | a stored check (masked) |
| `POST /v1/feedback/{id}` `{"correct": true}` | user agrees / disagrees with the verdict |
| `GET /v1/stats` | counters: verdicts, scam types, languages, sources (web / telegram), cache hits, feedback |
| `POST /v1/phone/check` `{"number": "+7 701 …"}` | kind of number + number of reports → verdict `fraud / suspicious / unknown` (never "safe") |
| `POST /v1/phone/report` `{"number": "…"}` | report a scam number (counted once per person per 30 days) |
| `POST /v1/telegram` | Telegram webhook; requires the `X-Telegram-Bot-Api-Secret-Token` header |
| `GET /v1/health`, `GET /v1/config` | service info |

## Evaluation

`make eval` compares **rules only** with **rules + AI** on `data/testset.jsonl`
(48 synthetic messages: 30 fraud, 18 legitimate, equally in KK/RU/EN). "Fraud" and
"suspicious" both count as flagged.

Rules only (deterministic, already measured): **precision 1.00, recall 0.77,
F1 0.87** — no legitimate message flagged; misses are scams without classic
keywords (e.g. "easy income", some bonus offers). Run `GEMINI_API_KEY=… make eval`
to fill in the hybrid row with the real model:

| Detector | Precision | Recall | F1 |
|---|---|---|---|
| Rules only | 1.00 | 0.77 | 0.87 |
| Rules + Gemini | _run it_ | _run it_ | _run it_ |

The test set was written by the authors from typical scam patterns; it shows the
method works and where it fails, not production accuracy. Next step: real
anonymised SMS.
