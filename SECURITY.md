# Security policy

## Reporting a problem

Please don't open a public issue. Use the
[private report form](https://github.com/typ8seq/silicon-top/security/advisories/new)
instead; only the maintainer can see it. Include the version
(`silicon-top --version`), what an attacker could do, and how to reproduce it.

This is a small project run by one person, so there is no guaranteed response
time. You will be credited in the advisory unless you prefer not to be.

## Supported versions

Only the [latest release](https://github.com/typ8seq/silicon-top/releases/latest)
gets fixes.

## What silicon-top does on your machine

- It runs `mactop` and a few built-in shell scripts as your user, locally or over
  your own ssh setup. It uses root only if you pass `--sudo`.
- It opens no network ports and sends no telemetry.
- It reads process names, network addresses and hardware readings, and only
  displays them.

Problems in mactop itself belong to
[that project](https://github.com/metaspartan/mactop).
