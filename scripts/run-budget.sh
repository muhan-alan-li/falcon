#!/bin/sh
# Start Budget on localhost and on the Tailscale address.
set -eu

ip=""
i=0
while [ "$i" -lt 30 ]; do
	ip=$(tailscale ip -4 2>/dev/null | head -n 1 || true)
	[ -n "$ip" ] && break
	i=$((i + 1))
	sleep 1
done
if [ -z "$ip" ]; then
	echo "Tailscale IP is not available" >&2
	exit 1
fi

exec "$HOME/.local/bin/budget" --data-dir "$HOME/budget/data" serve \
	--addr 127.0.0.1:8080 \
	--addr "$ip:8080"
