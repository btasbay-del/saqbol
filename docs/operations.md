# Operations: cost, monitoring, troubleshooting

## 1. Cost analysis

### What one check costs

| | Gemini | AWS |
|---|---|---|
| New message | **1** `generateContent` call (~600 input + ~150 output tokens) | 1 Lambda invocation (1–3 s × 256 MB ≈ 0.5 GB-s), ~6 DynamoDB writes, 2 reads |
| Message already checked (cache) | **0** | 1 Lambda invocation (~50 ms), 2 reads, 2 writes |
| Gemini quota exhausted | 0 (rules only) | same as cache |

The limit is the **Gemini free tier** (`llm_rpd`, default 400 new messages/day),
not AWS: AWS free capacity covers hundreds of thousands of checks per month.

### Monthly AWS cost (demo scale: 3 000 checks/month, eu-north-1)

Prices are list prices and change — re-check with the [AWS Pricing Calculator](https://calculator.aws/).

| Service | Usage | Always-free allowance | Cost |
|---|---|---|---|
| Lambda (arm64) | 3 000 invocations, ~1 500 GB-s | 1 M requests + 400 000 GB-s | **$0** |
| DynamoDB (provisioned 10 RCU / 10 WCU) | < 10 MB | 25 RCU + 25 WCU + 25 GB | **$0** |
| CloudFront | < 1 GB, < 50 000 requests | 1 TB + 10 M requests | **$0** |
| CloudWatch | < 0.5 GB logs, 5 custom metrics, 5 alarms, 1 dashboard | 5 GB, 10 metrics, 10 alarms, 3 dashboards | **$0** |
| SNS e-mail, SSM standard parameter, KMS AWS-managed key, Budgets | — | free | **$0** |
| API Gateway HTTP API | ~10 000 requests | — (Free plan) | ≈ $0.01 |
| S3 (website) | < 1 MB | — (Free plan) | < $0.01 |
| **NAT instance t3.micro** | 730 h + 8 GB disk + 1 public IPv4 | — (Free plan) | **≈ $12** |
| Gemini API | ≤ 400 calls/day | free tier | **$0** |
| **Total** | | | **≈ $12/month, paid from Free-plan credits** |

* AWS accounts created after 15 July 2025 are on the credit-based **Free plan**
  (credits instead of 12-month allowances). Creating an AWS Budget — which this
  project does — is one of the steps that earns extra credits.
* `t3.micro` is used: the Free plan allows only free-tier-eligible types and `t4g.micro` had no capacity in eu-north-1a. On a legacy free-tier account
  (750 h/month free) → total ≈ $0.
* **$0 mode:** `nat_mode = "none"` runs the Lambda outside the VPC, or stop the NAT
  between demos: `aws ec2 stop-instances --instance-ids $(terraform -chdir=terraform output -raw nat_instance_id)`.

### Cost optimizations implemented

| Optimization | Effect |
|---|---|
| NAT instance (t3.micro) instead of NAT Gateway | ≈ $32 → ≈ $12/month (or $0 with `none`) |
| DynamoDB gateway endpoint | database traffic never goes through NAT |
| Cache of identical messages (7 days) | repeated scams cost 0 Gemini calls |
| Rules-only fallback + daily budget | free tier can never be exceeded |
| Graviton (arm64) Lambda, Go (~4 MB binary, ~100 ms cold start) | ~20 % cheaper compute, short billed time |
| HTTP API instead of REST API | ~70 % cheaper per request |
| DynamoDB provisioned 10/10 inside always-free 25/25 | on-demand would bill every write |
| 5 custom metrics with one dimension | inside the 10 free metrics |
| 7-day log retention (dev), `PriceClass_100` | minimal storage and edge cost |

## 2. Monitoring

**Dashboard** (`terraform output dashboard_url`): API requests/4xx/5xx · checks,
fraud detected, cache hits, AI fallbacks · Lambda invocations, errors, p50/p90
duration · DynamoDB capacity and throttles.

**Custom metrics** (namespace `SaqBol`, dimension `Service=api`, sent as Embedded
Metric Format log lines): `Checks`, `CheckLatency`, `FraudDetected`, `CacheHits`,
`AIFallback`.

**Alarms → SNS e-mail**

| Alarm | Fires when | Meaning |
|---|---|---|
| `api-5xx` | ≥ 5 server errors in 5 min | Lambda or DynamoDB problem |
| `lambda-errors` | any invocation error | crash, timeout, init failure |
| `slow-checks` | p90 duration > 10 s for 10 min | Gemini slow or NAT problem |
| `ai-fallback` | ≥ 10 rules-only checks in 1 h | quota spent, key missing or Gemini down |
| `nat-instance-status` | EC2 system check failed | no internet for Lambda; instance auto-recovers |
| Budget | 50 % actual / 100 % forecast of $5 | cost guard-rail |

**Logs.** Every check is one JSON line: `id, verdict, risk, mode, lang, category,
cached, latency_ms` (no message text). CloudWatch Logs Insights:

```
fields @timestamp, verdict, risk, mode, lang, category, latency_ms
| filter msg = "check"
| stats count() by verdict, mode
```

Why did checks fall back to rules? `filter msg = "ai fallback" | stats count() by err`.

## 3. Troubleshooting

| Symptom | Likely cause | Fix |
|---|---|---|
| Every result says "ИИ недоступен / AI unavailable", `mode: rules_only` | Gemini key not set | `./scripts/set-secrets.sh` |
| Note "Дневной лимит ИИ исчерпан" | `llm_rpd` reached | wait until midnight Pacific time or raise `llm_rpd` (stay under AI Studio RPD) |
| Note "ИИ сейчас перегружен" often | `llm_rpm` too low for the traffic | raise `llm_rpm` up to your AI Studio RPM |
| Log `ai fallback` with `gemini generate: 400 … not found` | model id retired or renamed | set a current id in `gemini_model`, re-deploy |
| Log `ai fallback` with `400 … thinking` | thinking settings don't match the model | Gemini 3: `thinking_level = "minimal"`, `thinking_budget = -1`; Gemini 2.5: `thinking_level = ""`, `thinking_budget = 0` |
| All checks time out after ~15 s | no internet from the VPC (NAT stopped) | `aws ec2 start-instances …`, check `nat-instance-status`, or `nat_mode = "none"` |
| UI loads but `/v1/...` gives 403/404 | CloudFront still deploying after first apply | wait 5–10 minutes |
| Old UI after deploy | CDN cache | `aws cloudfront create-invalidation --distribution-id … --paths '/*'` (the deploy script does it) |
| Bot does not answer (cloud) | webhook not set or wrong URL | `./scripts/telegram-webhook.sh` and check `last_error_message` in its output |
| `getWebhookInfo` shows `401 Unauthorized` | Lambda has an old secret / route disabled | redeploy; check the Lambda log for `telegram webhook disabled` |
| Local bot: `webhook is active` | bot is in cloud mode | `go run ./cmd/telegrambot -delete-webhook` |
| HTTP 429 from the API | API Gateway throttling | expected under abuse; raise `api_throttle_rate` if legitimate |
| `terraform init` fails on backend | backend file missing | copy `environments/dev.backend.hcl.example` → `dev.backend.hcl`, set the bucket |
| A Free-plan account refuses a service | not on the Free plan list | upgrade to Paid plan (credits still apply; budget alert stays) |
