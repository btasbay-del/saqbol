#!/usr/bin/env bash
# Connect your Telegram bot to the deployed SaqBol API (cloud mode).
# The bot token is read without echo, used for these API calls only and
# stored nowhere — not in AWS, not in Terraform, not in this repo.
#
#   ./scripts/telegram-webhook.sh          # set the webhook
#   ./scripts/telegram-webhook.sh delete   # remove it (to use local polling)
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TF="terraform -chdir=$ROOT/terraform"

read -r -s -p "Telegram bot token (from @BotFather): " TOKEN; echo
API="https://api.telegram.org/bot${TOKEN}"

if [[ "${1:-}" == "delete" ]]; then
  curl -fsS "$API/deleteWebhook" >/dev/null && echo "Webhook removed."
  exit 0
fi

URL=$($TF output -raw telegram_webhook_url)
SECRET=$(aws ssm get-parameter --with-decryption --name "$($TF output -raw telegram_secret_param)" \
  --query Parameter.Value --output text)

curl -fsS "$API/setWebhook" \
  --data-urlencode "url=$URL" \
  --data-urlencode "secret_token=$SECRET" \
  --data-urlencode 'allowed_updates=["message"]' \
  --data-urlencode "drop_pending_updates=true" >/dev/null

curl -fsS "$API/setMyCommands" -H 'content-type: application/json' \
  -d '{"commands":[{"command":"start","description":"Как пользоваться / Қалай қолдану / How to use"}]}' >/dev/null

echo "Webhook set to: $URL"
curl -fsS "$API/getWebhookInfo" | jq '.result | {url, pending_update_count, last_error_message}'
echo "Now open your bot in Telegram, press Start and forward it a suspicious SMS."
