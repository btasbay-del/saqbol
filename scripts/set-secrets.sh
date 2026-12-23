#!/usr/bin/env bash
# Store the Gemini API key in SSM Parameter Store (never in Terraform state)
# and recycle the Lambda so new instances read it.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TF="terraform -chdir=$ROOT/terraform"
PARAM=$($TF output -raw gemini_key_param)
KEY="${GEMINI_API_KEY:-}"
if [[ -z "$KEY" ]]; then
  read -r -s -p "Gemini API key (https://aistudio.google.com/apikey): " KEY; echo
fi
aws ssm put-parameter --name "$PARAM" --type SecureString --overwrite --value "$KEY" >/dev/null
aws lambda update-function-configuration --function-name "$($TF output -raw function_name)" \
  --description "SaqBol: key rotated $(date -u +%FT%TZ)" >/dev/null
echo "Key stored in $PARAM; Lambda recycled."
