#!/bin/sh
# Starts betterbridge with the config at /etc/betterbridge/betterbridge.toml, or at a
# path the matterbridge image used, so existing mounts keep working.
set -eu

bin=/bin/betterbridge
conf=/etc/betterbridge/betterbridge.toml

# A -conf given in the container's command is used as is.
for arg in "$@"; do
	case "$arg" in
	-conf | --conf | -conf=* | --conf=*)
		exec "$bin" "$@"
		;;
	esac
done

if [ ! -e "$conf" ]; then
	for old in /etc/matterbridge/matterbridge.toml /matterbridge.toml; do
		if [ -e "$old" ]; then
			echo "WARNING: $old is deprecated, mount the config at $conf instead" >&2
			conf=$old
			break
		fi
	done
fi

exec "$bin" -conf "$conf" "$@"
