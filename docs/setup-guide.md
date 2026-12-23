# Setup and deployment guide

About 30 minutes for the first deployment (CloudFront needs 5–10 minutes to go live).

## 0. Prerequisites

| Tool | Version | Check |
|---|---|---|
| AWS account | Free or Paid plan; region **eu-north-1** (any region works) | — |
| AWS CLI v2 | configured with an IAM user that can create the resources | `aws sts get-caller-identity` |
| Terraform | ≥ 1.10 | `terraform version` |
| Go | ≥ 1.24 | `go version` |
| make, zip, jq, curl | any | — |
| Gemini API key | free: <https://aistudio.google.com/apikey> | AI Studio → *Rate limits* shows your RPM/RPD |

> **Model ids change often.** In AI Studio pick a current *Flash-Lite* model and
> put its exact id into `gemini_model` in `terraform/environments/dev.tfvars`.
> For Gemini 2.5 models use `thinking_level = ""` and `thinking_budget = 0`.

## 1. Run locally (no AWS)

```bash
make test        # unit tests
make run         # http://localhost:8080 with the demo model (no key needed)
make eval        # quality table on data/testset.jsonl (demo model)

export GEMINI_API_KEY=...      # with the real model:
make run
make eval                      # 48 Gemini calls, ~5 minutes at 10 requests/min
```

## 2. Terraform remote state (once per AWS account)

```bash
cd terraform/bootstrap
terraform init && terraform apply           # creates saqbol-tfstate-<account-id>
cd ..
cp environments/dev.backend.hcl.example environments/dev.backend.hcl
# edit the file: bucket = "saqbol-tfstate-<account-id>"
```

The state bucket is private, encrypted and versioned; locking uses an S3 lock
file (`use_lockfile = true`), so no DynamoDB lock table is needed.

## 3. Configure

`terraform/environments/dev.tfvars`:

```hcl
gemini_model = "gemini-3.1-flash-lite"   # exact id from AI Studio
llm_rpm      = 10                        # ≤ your RPM in AI Studio
llm_rpd      = 400                       # ≤ your RPD (keep some headroom)
alert_email  = "you@example.com"         # alarms + $5 budget alert (confirm the e-mail)
```

## 4. Deploy

```bash
./scripts/deploy.sh dev
```

The script runs the tests, cross-compiles the Lambda for `linux/arm64`
(`build/api.zip`), runs `terraform init` and `terraform apply` (≈ 55 resources)
and refreshes the CDN. The same by hand:

```bash
make build
terraform -chdir=terraform init -backend-config=environments/dev.backend.hcl
terraform -chdir=terraform plan  -var-file=environments/dev.tfvars -out tfplan
terraform -chdir=terraform apply tfplan
```

## 5. Store the Gemini key

```bash
./scripts/set-secrets.sh      # asks for the key without showing it
```

The key goes to SSM Parameter Store as a SecureString; the Lambda is recycled so
new instances read it. Until then the site works in rules-only mode.

## 6. Verify

```bash
./scripts/smoke-test.sh
terraform -chdir=terraform output app_url        # open in a browser
terraform -chdir=terraform output dashboard_url
```

Expected: `verdict: fraud`, `mode: hybrid`, an explanation in Russian,
latency 1–5 s. `mode: rules_only` means the key is not set yet.

## 7. Telegram bot

1. In Telegram open **@BotFather** → `/newbot` → choose a name and a username
   ending in `bot`. BotFather gives you a **token** — treat it like a password.
2. **Try it locally first** (no AWS needed):
   ```bash
   read -s "TELEGRAM_BOT_TOKEN?Bot token: "; export TELEGRAM_BOT_TOKEN
   make bot            # demo model; add GEMINI_API_KEY for the real AI
   ```
   Open your bot in Telegram, press **Start**, forward it an SMS.
3. **Connect it to the cloud** (after step 4–5 above):
   ```bash
   ./scripts/telegram-webhook.sh
   ```
   The script asks for the token without showing it, registers
   `…/v1/telegram` with the secret from SSM and prints the webhook status.
   The token is not saved anywhere.

A bot works either with a webhook (cloud) or with polling (laptop), not both.
To go back to local polling: `./scripts/telegram-webhook.sh delete`, or run
`go run ./cmd/telegrambot -delete-webhook`.

## 8. Production profile

```bash
cp terraform/environments/prod.backend.hcl.example terraform/environments/prod.backend.hcl
./scripts/deploy.sh prod
```

`prod.tfvars` adds X-Ray tracing, DynamoDB point-in-time recovery, VPC flow logs,
30-day logs and table deletion protection. For a managed, highly available NAT
set `nat_mode = "gateway"` (≈ $32/month — not free).

## 9. Tear down

```bash
make destroy ENV=dev
```

The state bucket is protected (`prevent_destroy`); delete it by hand when done.
