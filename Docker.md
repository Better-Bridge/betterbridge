# Docker

Container images are built by GitHub Actions
(`.github/workflows/docker-publish.yml`) and published to the GitHub Container
Registry as `ghcr.io/better-bridge/betterbridge`.

## When images are built

| Event | Tags pushed |
| --- | --- |
| Push to `master` | `latest`, `master`, `sha-<commit>` |
| Push of a tag such as `v1.2.3` | `1.2.3`, `1.2`, `1`, `sha-<commit>` |
| Pull request | none: the image is built for `linux/amd64` only, as a check |

Pushed images cover `linux/amd64` and `linux/arm64`. The workflow logs in with
the run's own `GITHUB_TOKEN`, so no secrets need to be set up.

To publish a release image, tag the commit and push the tag:

```sh
git tag v1.2.3
git push origin v1.2.3
```

Follow the build under the repository's **Actions** tab, workflow "Build and
Push Docker Image".

## Making the image public

A new package on GitHub is private, so pulling it needs a login. To let anyone
pull it (needed once):

1. Open <https://github.com/orgs/Better-Bridge/packages/container/package/betterbridge>.
2. Click **Package settings**.
3. Under **Danger Zone**, click **Change visibility**, choose **Public** and
   confirm.

If **Public** can't be chosen, the organization doesn't allow public packages:
allow them in the organization's **Settings → Packages**, then repeat step 3.

## Running with Docker Compose

The image reads its configuration from `/etc/betterbridge/betterbridge.toml`.
In the folder with your `betterbridge.toml`, create `docker-compose.yml`:

```yml
services:
  betterbridge:
    image: ghcr.io/better-bridge/betterbridge:latest
    restart: unless-stopped
    volumes:
      - ./betterbridge.toml:/etc/betterbridge/betterbridge.toml:ro
      - ./data:/data
#    command: -debug
```

Moving from the matterbridge image: a config mounted at the old paths,
`/etc/matterbridge/matterbridge.toml` or `/matterbridge.toml`, is still read when
nothing is mounted at the new path, and the log shows a warning to move it.

The `./data` folder keeps files that must survive a restart. The Telegram
bridge saves its login there when its settings say:

```toml
SessionFile="/data/telegram.session"
```

Without it, the bot logs in again every time the container starts.

Start the bridge and follow its log:

```sh
docker compose pull
docker compose up -d
docker compose logs -f
```

To update to the newest image, run `docker compose pull` and
`docker compose up -d` again.

## Building the image yourself

```sh
docker build -t betterbridge .
```

Then use `image: betterbridge` in `docker-compose.yml`.
