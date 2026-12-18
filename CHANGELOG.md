# 2.1.1

* Security: release binaries are built with Go 1.27.5 and embed ejson v1.7.1. This fixes the Go standard library advisories that `govulncheck -mode=binary` reports for 2.1.0.
* With `--trim-underscore`, `ejson2env` now exits with an error before printing anything when two keys trim to the same name, such as `REGION` and `_REGION`. Previously one of the values was exported at random.

# 2.1.0

* Read environment variables from EJSON v2 files using EJSON 1.7.0. Existing v1 files remain supported.

# 2.0.10

* Security: release binaries are built with Go 1.27.4 and golang.org/x/crypto v0.59.0, and embed ejson v1.6.0 in place of v1.3.3. This fixes the Go standard library and golang.org/x/crypto advisories that `govulncheck -mode=binary` reports for 2.0.9.

# 2.0.9

* Security: keys are re-validated as POSIX shell names when exported, so `--trim-underscore` can no longer turn a key such as `_` into an empty name. In quiet mode an empty name produced a line beginning with `=`, which zsh runs as a command even under `eval "$(...)"`.
* Security: the documented shell invocation now quotes the command substitution, `eval "$(ejson2env ...)"`. Existing callers must update their invocation; upgrading the binary does not change caller shell code.
* Values containing tabs or beginning with `=` are no longer altered.

# 2.0.8 

Adds sanitization to output during decryption.

# 2.0.7

Bumps golang.org/x/crypto from 0.17.0 to 0.31.0

# 2.0.5

Bump to go 1.18.1 and ejson 1.3.3

# 2.0.4

Move to goreleaser, update dependencies
