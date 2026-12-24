#!/usr/bin/env bash
# Shared helpers for the `mise run secrets:*` tasks.
#
# Secret values only ever travel through pipes (stdin -> jq length check ->
# `aws ssm put-parameter --value file:///dev/stdin`). They are
# never passed as command-line arguments (visible in `ps` and shell history),
# never written to disk, and never printed. Only names and metadata
# (type, version, last-modified) are shown.
#
# Environment overrides:
#   MICUP_ENV               environment name (default: production)
#   MICUP_SSM_PREFIX        parameter prefix (default: /micup/$MICUP_ENV)
#   MICUP_API_FUNCTION      API Lambda name (default: micup-$MICUP_ENV-api)
#   AWS_REGION / AWS_PROFILE / AWS_ENDPOINT_URL  usual AWS CLI settings

MICUP_ENV="${MICUP_ENV:-production}"
MICUP_SSM_PREFIX="${MICUP_SSM_PREFIX:-/micup/${MICUP_ENV}}"
MICUP_API_FUNCTION="${MICUP_API_FUNCTION:-micup-${MICUP_ENV}-api}"
export AWS_REGION="${AWS_REGION:-us-east-2}"
# .mise.toml disables IMDS for local work; the CLI must still use real
# credentials from the shell/profile, so nothing else is overridden here.

# Known secrets: short name -> minimum length in bytes. Keep in sync with
# infra/secrets.tf and docs (RUNBOOK.md "Secrets").
declare -A SECRET_MIN_LENGTH=(
  [auth-secret]=32
  [origin-verify]=32
  [vapid-private-key]=43
)

secret_names() {
  printf '%s\n' "${!SECRET_MIN_LENGTH[@]}" | sort
}

die() {
  echo "error: $*" >&2
  exit 1
}

require_secret_name() {
  local name=${1:-}
  [[ -n "${name}" ]] || die "missing secret name (known: $(secret_names | paste -sd, -))"
  [[ -n "${SECRET_MIN_LENGTH[${name}]+x}" ]] || die "unknown secret '${name}' (known: $(secret_names | paste -sd, -))"
}

param_path() {
  echo "${MICUP_SSM_PREFIX}/$1"
}

# Prints the current version of a parameter, or nothing when it is missing.
# Uses DescribeParameters, which never returns values.
param_version() {
  aws ssm describe-parameters \
    --parameter-filters "Key=Name,Option=Equals,Values=$1" \
    --query 'Parameters[0].Version' --output text 2>/dev/null | grep -v '^None$' || true
}

# Validates a value on stdin and passes it through unchanged on stdout
# (minus one trailing newline from piped input). Fails without echoing the
# value when it is shorter than MIN_LENGTH.
# Usage: <value-on-stdin> | check_value MIN_LENGTH | put_parameter_from_stdin NAME OVERWRITE
check_value() {
  jq -Rsj --argjson min "$1" '
    rtrimstr("\n") as $value
    | if ($value | length) < $min
      then error("value is shorter than \($min) characters; nothing was written")
      else $value
      end'
}

# Writes stdin to the SecureString parameter NAME (default aws/ssm key,
# Standard tier). `--value file:///dev/stdin` makes the CLI read the value from
# the pipe, so it is never an argv element.
put_parameter_from_stdin() {
  local overwrite_arg=--no-overwrite value
  [[ "$2" == "true" ]] && overwrite_arg=--overwrite
  # Held only in this shell's memory; an empty value means an upstream step
  # already failed and reported why.
  value=$(cat)
  if [[ -z "${value}" ]]; then
    echo "error: no value to write; $1 was not changed" >&2
    return 1
  fi
  printf '%s' "${value}" | aws ssm put-parameter --name "$1" --type SecureString --tier Standard \
    "${overwrite_arg}" --value file:///dev/stdin --query Version --output text
}

# Refuses to replace an existing parameter unless --force was given.
# Echoes the overwrite flag (true|false) for put_parameter_from_stdin.
overwrite_flag() {
  local path=$1 force=$2 version
  version=$(param_version "${path}")
  if [[ -n "${version}" && "${force}" != "true" ]]; then
    die "${path} already exists (version ${version}). Re-run with --force to replace it (RUNBOOK Secrets: rotating auth-secret signs every user out; origin-verify also needs secrets:push-origin-verify)."
  fi
  if [[ -n "${version}" ]]; then echo true; else echo false; fi
}
