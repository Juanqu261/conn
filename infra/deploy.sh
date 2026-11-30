#!/usr/bin/env bash
# Build the Conn image, push it, and roll it out to Cloud Run.
#
#   infra/deploy.sh            build, push, migrate, deploy
#   infra/deploy.sh --secrets  only (re)set secret values, then exit
#
# Needs: terraform, gcloud (logged in, plus application-default credentials),
# docker, git, openssl, and infra/terraform.tfvars.
#
# First run: Terraform creates the registry, service account, and empty
# secrets; the script asks for the Neon connection string and the GitHub
# OAuth client secret (input is hidden and goes straight to Secret Manager),
# generates CONN_SECRET_KEY, then builds and deploys. Later runs only build
# and deploy.
set -euo pipefail

infra="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "$infra/.." && pwd)"
cd "$infra"

die() { echo "deploy: $*" >&2; exit 1; }
step() { printf '\n==> %s\n' "$*"; }

for tool in terraform gcloud docker git openssl; do
  command -v "$tool" >/dev/null || die "$tool is not on PATH"
done
[[ -f terraform.tfvars ]] || die "copy infra/terraform.tfvars.example to infra/terraform.tfvars and fill it in"

tfvar() { sed -n "s/^[[:space:]]*$1[[:space:]]*=[[:space:]]*\"\(.*\)\".*/\1/p" terraform.tfvars | head -n1; }
project="$(tfvar project_id)"
region="$(tfvar region)"
region="${region:-us-east1}"
[[ -n "$project" ]] || die "project_id is missing from terraform.tfvars"

# --- Secrets ----------------------------------------------------------------

has_version() {
  [[ -n "$(gcloud secrets versions list "$1" --project "$project" \
    --filter='state=ENABLED' --limit=1 --format='value(name)' 2>/dev/null)" ]]
}

add_version() { # name, value from stdin
  gcloud secrets versions add "$1" --project "$project" --data-file=- >/dev/null
  echo "    stored a new version of $1"
}

prompt_secret() { # name, prompt
  local value
  read -rsp "$2: " value
  echo >&2 # stdout carries only the value
  # Terminals can inject control sequences into hidden input: focus reports
  # (ESC[I, ESC[O) when you switch windows to copy the value, and bracketed
  # paste markers (ESC[200~, ESC[201~). Drop them, carriage returns, and
  # surrounding whitespace.
  value="$(printf '%s' "$value" | sed -E $'s/\x1b\\[[0-9;?]*[ -/]*[@-~]//g' | tr -d '\r\n')"
  value="${value#"${value%%[![:space:]]*}"}"
  value="${value%"${value##*[![:space:]]}"}"
  [[ -n "$value" ]] || die "$1 needs a value"
  [[ "$value" != *[[:cntrl:]]* ]] || die "$1 contains control characters; paste it again"
  printf '%s' "$value"
}

# GitHub answers a made-up code with bad_verification_code when the client
# ID and secret match, and with incorrect_client_credentials when they do not.
check_github_secret() { # secret
  local client_id answer
  client_id="$(tfvar github_client_id)"
  answer="$(curl -sS -X POST https://github.com/login/oauth/access_token -H 'Accept: application/json' \
    --data-urlencode "client_id=$client_id" --data-urlencode "client_secret=$1" --data-urlencode code=conn-deploy-check)"
  case "$answer" in
    *bad_verification_code*) echo "    GitHub accepted the client ID and secret" >&2 ;;
    *incorrect_client_credentials*) die "GitHub rejected client ID $client_id with that secret; check both on the OAuth app" ;;
    *) die "could not verify the GitHub credentials: $answer" ;;
  esac
}

latest_version() { # secret name -> newest enabled version number
  gcloud secrets versions list "$1" --project "$project" --filter='state=ENABLED' \
    --sort-by='~createTime' --limit=1 --format='value(name.basename())'
}

fill_secrets() { # "force" re-asks for values that already exist
  local force="${1:-}" secrets db gh key
  secrets="$(terraform output -json secrets | tr -d ' \r\n')"
  db="$(sed -n 's/.*"database_url":"\([^"]*\)".*/\1/p' <<<"$secrets")"
  gh="$(sed -n 's/.*"github_client_secret":"\([^"]*\)".*/\1/p' <<<"$secrets")"
  key="$(sed -n 's/.*"secret_key":"\([^"]*\)".*/\1/p' <<<"$secrets")"

  if [[ -n "$force" ]] || ! has_version "$db"; then
    echo "    Neon: use the DIRECT connection string (host without -pooler)."
    echo "    conn server holds a LISTEN connection, which a pooler drops."
    local url
    url="$(prompt_secret "$db" "Neon connection string")"
    [[ "$url" == postgres*://* ]] || die "that does not look like a postgres:// URL"
    [[ "$url" != *-pooler.* ]] || die "that is the pooled endpoint; copy the direct one (untick 'Connection pooling' in Neon)"
    printf '%s' "$url" | add_version "$db"
  fi
  if [[ -n "$force" ]] || ! has_version "$gh"; then
    local client_secret
    client_secret="$(prompt_secret "$gh" "GitHub OAuth client secret")"
    check_github_secret "$client_secret"
    printf '%s' "$client_secret" | add_version "$gh"
  fi
  if ! has_version "$key"; then
    echo "    generating CONN_SECRET_KEY (encrypts Slack and Discord bridge URLs)"
    openssl rand -base64 32 | tr -d '\n' | add_version "$key"
  fi
}

# --- Bootstrap --------------------------------------------------------------

step "Terraform init"
terraform init -input=false >/dev/null

if ! terraform output -raw image_repository >/dev/null 2>&1; then
  step "First run: enabling bootstrap APIs on $project"
  gcloud services enable cloudresourcemanager.googleapis.com serviceusage.googleapis.com --project "$project"

  step "First run: registry, service account, and secrets"
  terraform apply -input=false -auto-approve -var image=
fi

if [[ "${1:-}" == "--secrets" ]]; then
  step "Setting secret values"
  fill_secrets force
  echo "Done. Run infra/deploy.sh to roll out a revision that reads them."
  exit 0
fi

step "Checking secrets"
fill_secrets

# --- Image ------------------------------------------------------------------

repository="$(terraform output -raw image_repository)"
tag="$(git -C "$root" rev-parse --short=12 HEAD)"
if [[ -n "$(git -C "$root" status --porcelain)" ]]; then
  tag="$tag-dirty-$(date -u +%Y%m%d%H%M%S)"
fi
image="$repository/conn:$tag"

step "Building $image"
docker build --platform linux/amd64 --build-arg "CONN_VERSION=$tag" -t "$image" "$root"

step "Pushing"
gcloud auth configure-docker "$region-docker.pkg.dev" --quiet >/dev/null 2>&1
docker push "$image"

# --- Rollout ----------------------------------------------------------------

step "Migrating and deploying"
secrets="$(terraform output -json secrets | tr -d ' \r\n')"
versions=""
for key in database_url github_client_secret secret_key; do
  name="$(sed -n "s/.*\"$key\":\"\([^\"]*\)\".*/\1/p" <<<"$secrets")"
  versions+="${versions:+,}\"$key\"=\"$(latest_version "$name")\""
done
echo "    secret versions: {$versions}"
terraform apply -input=false -auto-approve -var "image=$image" -var "secret_versions={$versions}"

url="$(terraform output -raw url)"
step "Checking $url/readyz"
curl -fsS "$url/readyz" && echo

cat <<EOF

Conn is live at $url

GitHub OAuth app (Device Flow enabled), authorization callback URL:
  $(terraform output -raw oauth_callback_url)

CLI and Kiro against this server:
  CONN_SERVER_URL=$url conn login
EOF
