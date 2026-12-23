#!/usr/bin/env bash
# Adds demo reports for the example number "+7 747 123 00 99" in the cloud,
# so the phone tab shows the "fraud" verdict during the demo (the local
# devserver seeds the same number by itself). The reports expire in 30 days.
#
#   ./scripts/seed-demo-phone.sh [dev|prod]
set -euo pipefail

ENV="${1:-dev}"
NAME="saqbol-${ENV}"
NUMBER="+77471230099"
REPORTS="${REPORTS:-4}"

pepper=$(aws ssm get-parameter --name "/${NAME}/phone-pepper" --with-decryption \
  --query Parameter.Value --output text)
hash=$(printf '%s' "$NUMBER" | openssl dgst -sha256 -hmac "$pepper" | awk '{print substr($NF,1,40)}')
ttl=$(( $(date +%s) + 30 * 24 * 3600 ))

aws dynamodb put-item --table-name "${NAME}-table" --item \
  "{\"pk\":{\"S\":\"PHONE#${hash}\"},\"sk\":{\"S\":\"META\"},\"reports\":{\"N\":\"${REPORTS}\"},\"ttl\":{\"N\":\"${ttl}\"}}"

echo "Demo number ${NUMBER}: ${REPORTS} reports added (expire in 30 days)."
