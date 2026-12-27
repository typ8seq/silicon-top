# Contributing

Thanks for helping. Bug reports, ideas and pull requests are all welcome, and
everyone taking part is expected to follow the [code of conduct](CODE_OF_CONDUCT.md).

## Issues

[Open an issue](https://github.com/typ8seq/silicon-top/issues/new/choose) and pick a
form. Issues are public, and screenshots show process names, IP addresses and host
names, so redact them first. Report security problems [privately](SECURITY.md).

For anything bigger than a small fix, open an issue before you write code, so you
don't spend time on something that won't be merged.

## Pull requests

1. Fork the repository and make a branch.
2. Make your change. Keep each pull request to one topic.
3. Run `make lint` and `make test`.
4. Open the pull request against `main` and fill in the template.

The maintainer reviews and merges every change. Checks on your pull request start
once the maintainer approves the run, so it's normal for them to wait at first.

Please leave `.github/` alone unless you agreed on the change in an issue.

## Working on the code

You need the Go version named in `go.mod`. You don't need a Mac:

```sh
make run          # play back a recorded M4 capture
make run-intel    # the same for an Intel Mac
make test
```

- [docs/DESIGN.md](docs/DESIGN.md) explains how the pieces fit together.
- Changes to layout or panels need a test in `internal/ui`. The tests check that
  every frame fits the terminal exactly at several sizes.
- If you add or update a dependency, run
  `scripts/licenses.sh > THIRD_PARTY_LICENSES`.
- If you change how something looks, `make vhs` re-renders the screenshots. It needs
  vhs, ttyd and ffmpeg.

New captures in `fixtures/` must not contain personal data. Replace user names, app
names, volume names and hardware IDs before you commit.

By contributing, you agree that your work is released under the [MIT license](LICENSE).
