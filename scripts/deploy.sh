#!/usr/bin/env bash
# Build the Lambda, apply Terraform for an environment, refresh the CDN.
#   ./scripts/deploy.sh dev
set -euo pipefail
ENV="${1:-dev}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

[[ -f "terraform/environments/${ENV}.backend.hcl" ]] || {
  echo "missing terraform/environments/${ENV}.backend.hcl (copy the .example, see docs/setup-guide.md)"; exit 1; }

make test build
terraform -chdir=terraform init -input=false -backend-config="environments/${ENV}.backend.hcl"
terraform -chdir=terraform apply -input=false -var-file="environments/${ENV}.tfvars"

DIST=$(terraform -chdir=terraform output -raw cloudfront_distribution_id)
aws cloudfront create-invalidation --distribution-id "$DIST" --paths '/*' >/dev/null
echo
echo "App:        $(terraform -chdir=terraform output -raw app_url)"
echo "Dashboard:  $(terraform -chdir=terraform output -raw dashboard_url)"
PARAM=$(terraform -chdir=terraform output -raw gemini_key_param)
if [[ "$(aws ssm get-parameter --with-decryption --name "$PARAM" --query Parameter.Value --output text)" == CHANGE_ME* ]]; then
  echo
  echo "NEXT: set the Gemini API key →  ./scripts/set-secrets.sh"
fi
