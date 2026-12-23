# Installing and building

## Requirements

- Linux with unprivileged user namespaces.
- [bubblewrap](https://github.com/containers/bubblewrap) (`bwrap`) on `PATH`, not setuid. The `overlay` mount mode on a directory needs bubblewrap 0.11.0 or newer and Linux 5.11 or newer. An `overlay` on a regular file does not need them.
- To build: Go 1.27.5 or newer (1.27.4 has standard-library vulnerabilities). Debian 13's `golang-go` is older: install Go from go.dev. `apt install bubblewrap` provides bubblewrap.

## Build and install

Build a static binary and install it **outside any working directory**:

```sh
git clone https://github.com/r4d01/masen.git ~/opt/masen-src      # not inside a project you sandbox
cd ~/opt/masen-src
CGO_ENABLED=0 go build -trimpath -o masen ./cmd/masen
mkdir -p ~/.local/bin
install -m 0755 masen ~/.local/bin/masen
```

Check that `~/.local/bin` is on your `PATH`:

```sh
command -v masen
```

If that prints nothing, add this line to the startup file of your shell and open a new shell:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

Release builds for both targets:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o dist/masen-linux-amd64 ./cmd/masen
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o dist/masen-linux-arm64 ./cmd/masen
```

## Why the binary must stay outside the working directory

masen is never setuid. It refuses to run when its own binary, or the `bwrap` it uses, lies inside the working directory or an `rw` mount, because the program could replace it and the next run would execute that code on the host. You can sandbox the masen source checkout with a copy of masen that is installed outside it. The masen and `bwrap` executables must be outside the working directory and outside every `rw` mount. The refusal is an error with exit code 125 (see [exit-codes.md](exit-codes.md)).

## Development

```sh
test -z "$(gofmt -l .)" && go vet ./... && go vet -tags integration ./... && go vet -tags e2e ./...   # lint
go test ./...                          # unit
go test -tags integration ./...        # integration
go test -tags e2e -count=1 ./e2e/...   # end-to-end (needs bwrap)
```
