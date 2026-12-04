# Running betterbridge

This page is about running betterbridge from CLI, or as a service. For setup, see [setup.md](setup.md). For
configuration, see [config.md](config.md).

## Command-line

```bash
Usage of ./betterbridge:
  -conf string
        config file (default "betterbridge.toml")
  -debug
        enable debug
  -gops
        enable gops agent
  -nocolor
        disable colored logs
  -version
        show version
```

Without `-conf`, betterbridge reads `betterbridge.toml`, or `matterbridge.toml` when only
that exists. See [config.md](config.md#configuration-file-and-environment-variables).

## docker-compose image

See [Docker.md](../Docker.md) for the published image, how to run it with Docker
Compose, and how to build it yourself.

## Service integrations

### systemd

A sample systemd unit to run betterbridge in the background, restarting if necessary.

`/etc/systemd/system/betterbridge.service`, remember to correct `ExecStart=` and `User=`

```dosini
[Unit]
Description=Betterbridge daemon
After=network-online.target

[Service]
Type=simple
ExecStart=/path/to/your/betterbridge/binary -conf /path/to/your/betterbridge.toml
Restart=always
RestartSec=5s
User=betterbridge

[Install]
WantedBy=multi-user.target
```

Reload systemd with `sudo systemctl daemon-reload`, enable on system start and now with `sudo systemctl enable --now betterbridge.service`

### OpenRC

A sample OpenRC service to run betterbridge in the background.

/etc/init.d/betterbridge

```sh
#!/sbin/openrc-run
# Copyright 2021-2022 Gentoo Authors
# Distributed under the terms of the GNU General Public License v2

command=/usr/bin/betterbridge
command_args="-conf ${BETTERBRIDGE_CONF:-${MATTERBRIDGE_CONF:-/etc/betterbridge/betterbridge.toml}} ${BETTERBRIDGE_ARGS:-${MATTERBRIDGE_ARGS}}"
command_user="betterbridge:betterbridge"
pidfile="/run/${RC_SVCNAME}.pid"
command_background=1

depend() {
    need net
}
```

Enable with `sudo rc-update add betterbridge default`

Start with `sudo rc-service betterbridge start`
