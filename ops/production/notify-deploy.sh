#!/bin/sh
# Usage: sh notify-deploy.sh SITE EXIT_STATUS [REVISION]
# Read the URL only on the deploy machine. An explicit NTFY_TOPIC= opts out.
if [ "${NTFY_TOPIC+set}" != set ]; then
  file="${HOME:-}/.config/deploy-notifications/topic"
  [ -r "$file" ] || exit 0
  IFS= read -r NTFY_TOPIC < "$file" || [ -n "$NTFY_TOPIC" ] || exit 0
fi
case "$NTFY_TOPIC" in
  https://*) ;;
  *) exit 0 ;;
esac

if [ "$2" = 0 ]; then
  title="$1 deployed"
  tag=rocket
  revision=${3:-${DEPLOY_SHA:-$(git rev-parse --verify HEAD 2>/dev/null || true)}}
  case "$revision" in
    ''|unknown) message="Deployed to production." ;;
    *)
      # Shorten Git IDs only in the push. Keep custom release tags intact.
      version=$(printf '%s' "$revision" | sed -E 's/^([[:xdigit:]]{7})[[:xdigit:]]+/\1/')
      message="Version $version deployed to production."
      ;;
  esac
else
  title="$1 deploy FAILED"
  tag=rotating_light
  message="Production deploy exited $2. Check the logs and live version before retrying."
fi

# Keep deploy credentials out of curl and bound the delay if ntfy is down.
env -i PATH="$PATH" curl -q -fsS --connect-timeout 3 --max-time 8 \
  -H "Title: $title" -H "Tags: $tag" --data-raw "$message" \
  --url "$NTFY_TOPIC" >/dev/null 2>&1 || true
