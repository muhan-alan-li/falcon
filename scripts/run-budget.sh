#!/bin/sh
# Start Budget on localhost only. Cloudflare Tunnel is the one way in.
set -eu

exec "$HOME/.local/bin/budget" --data-dir "$HOME/budget/data" serve \
	--addr 127.0.0.1:8080
