# alp linux

## code generation
This project will only compile if all source code is available.
Note: Since version 1.1.12, the generated code was also added to git, due to not easily fixable problems with releasing for nixos,
so the following step is optional, or only required when the openapi specs change:
```
go generate
```

## alp init
> WARNING: `alp init` requires real root (uid and euid 0). It writes the config
> atomically as `root:alp 0640` in a `root:alp 0750` directory and never prints
> the generated secret. Do not make the config world readable.

You will need to swap the ip in the following command:
```
go build -o alp main.go && sudo ./alp init -t 10.0.0.3:7654 -l trace
```

## alp auth
`go run main.go auth -l trace` is for development only. Production PAM must call
the setgid wrapper (`/run/wrappers/bin/alp auth` on NixOS or `/usr/sbin/alp auth`
elsewhere), which runs the fixed, non-root-hardened auth flow.

## test execution

### all tests
```
go test --timeout 20m
```

### specific tests
e.g.:
```
docker build . -f test/docker-scenarios/fallback-to-password-prompt-bad-password/Dockerfile -t test --progress=plain
```

## release

The `release.sh` script requires a `GITHUB_TOKEN` environment variable with `repo` scope to upload artifacts to GitHub.

```bash
export GITHUB_TOKEN=your_token_here
./release.sh <major>.<minor>.<patch>
```
