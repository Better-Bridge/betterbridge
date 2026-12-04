# betterbridge

A simple chat bridge: letting people be where they want to be with the magic of [interoperability](https://en.wikipedia.org/wiki/Interoperability).

> [!NOTE]
> betterbridge is a fork of [matterbridge-org/matterbridge](https://github.com/matterbridge-org/matterbridge),
> itself the community-maintained fork of [42wim/matterbridge](https://github.com/42wim/matterbridge).
> Configurations written for matterbridge keep working.

betterbridge is a solution to connect users on different platforms/protocols, allowing them to chat in the best
conditions possible.

> [!WARNING]
> matterbridge-org/matterbridge, which betterbridge is forked from, edited the history of the project to remove ~100MB
> of vendoring.
> This will faciliate review of new PRs, see [community/#5](https://github.com/matterbridge-org/community/issues/5)
> for the reasons why they did this and how to make sure no backdoors were introduced in this process.

## Features

Many features are available, but not all of them are supported on all protocols:

- [x] Bridge many rooms from supported protocols
- [x] Message threads/topics, and replies
- [x] Attachments, file uploads, and inline images
- [x] Transparent bridging with spoofed usernames and avatars
- [x] Private groups

**The complete and up-to-date list of supported protocols is in [docs/protocols/](docs/protocols/).** Additionally, we
have an [API for 3rd party integration](https://github.com/42wim/matterbridge/wiki/Features#api) if you'd like to add a
custom bridge without implementing it in this codebase.

![Screenshot of users discussing from different networks through the bridge](https://user-images.githubusercontent.com/849975/52647227-9c3a5300-2ee4-11e9-9c57-ea096473aba8.png)

## Getting started with betterbridge

Get betterbridge up-and-running in a few minutes in 3 simple steps:

- [Setting up betterbridge](docs/setup.md) (see [docs/compiling.md](docs/compiling.md) for compiling from source)
- [Configuring betterbridge](docs/config.md)
- [Running betterbridge](docs/running.md) (CLI or as a systemd service)

Docker images: see [Docker.md](Docker.md).

## Documentation

See [docs/](docs/) folder in this repository.

## Contributing

You are welcome to submit pull requests, report bugs and request new features. betterbridge is a volunteer-run project
and you are expected to behave with respect for the maintainers and other users. In particular, harassment and hate
speech are not welcome.

For more development guidelines, see [docs/development/](docs/development/).

### Version policy

betterbridge requires go 1.26. The required go version may be bumped at any time, but we will always wait at least 1
month after a golang release before bumping our requirements.

While we would like to support older golang releases in order to target older distros, the problem is we have many
upstream dependencies with many different versioning policies. go has no LTS version, and promises
backwards-compatibility. See [this issue](https://github.com/matterbridge-org/matterbridge/issues/203) for more
discussion on the topic.

Please note it is still possible to compile betterbridge on stable distros such as Debian stable, just not with the
distro-packaged compiler. You will need to use official golang binaries, or nix/guix packages, etc.

### License

This project is licensed under the [GNU AGPLv3 license](LICENSE) since after commit
`20988f6446c6ad3ea416044712e634d3ed85ee53`. It was relicensed following discussion in
[commmunity/#10](https://github.com/matterbridge-org/community/issues/10). Apart from the obvious advantages of copyleft
to promote innovation and cooperation, in very practical terms, we had to use either `GPL` or `AGPL` to include the
`whatsappmulti` bridge in official builds and deprecate the broken legacy `whatsapp` bridge. When contributing to
betterbridge development, you agree that your contributions will be published under that license.

Commits up-to `20988f6446c6ad3ea416044712e634d3ed85ee53` remain available under the looser [Apache License 2.0](LICENSE.old).

### Chat with us

Questions or want to see the bridge in action? Join us on:

- IRC: #betterbridge on [Libera.Chat][bb-irc]
- Matrix: [#betterbridge:matrix.org][bb-matrix]
- Discord: [betterbridge][bb-discord]
- Telegram: [betterbridge][bb-telegram]

## Thanks

betterbridge wouldn't exist without matterbridge: without amazing libraries, without [@42wim](https://github.com/42wim)
who started the project, without the [matterbridge-org](https://github.com/matterbridge-org) maintainers who kept it
going, and without the 100+ contributors who participated in this adventure. See [docs/credits.md](docs/credits.md) for
more complete credits.

<!-- Links -->

[bb-discord]: https://discord.gg/PuXBek2Nr7
[bb-irc]: https://web.libera.chat/#betterbridge
[bb-matrix]: https://matrix.to/#/#betterbridge:matrix.org
[bb-telegram]: https://t.me/betterbridge/1
