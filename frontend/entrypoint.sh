#!/bin/sh
set -eu

export PORT="${PORT:-80}"
export API_UPSTREAM="${API_UPSTREAM:-http://backend:8080}"

if [ -z "${NGINX_RESOLVERS:-}" ]; then
  resolvers="$(awk '/^nameserver/{
    ip=$2;
    if (ip ~ /:/) ip="[" ip "]";
    out = (out ? out " " : "") ip;
  } END { print out }' /etc/resolv.conf)"
  export NGINX_RESOLVERS="${resolvers:-127.0.0.11}"
fi

envsubst '${PORT} ${API_UPSTREAM} ${NGINX_RESOLVERS}' \
  < /etc/nginx/templates/default.conf.template \
  > /etc/nginx/conf.d/default.conf

exec nginx -g 'daemon off;'
