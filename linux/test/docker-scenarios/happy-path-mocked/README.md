# happy-path-mocked

This test scenario sets up pam in a Docker Image build to use alp as the main authentication
mechanism.

Then, an authentication attempt is made by running the `su root` command.

The authentication should succeed (zero exit code of alp) because a local mock android server
(`test/docker-scenarios/parallel-first-outcome-wins/mock/main.go`) answers the encrypted alp
auth request positively.

`mockSuccess` is intentionally ignored for non-root/setgid invocations, so the scenario uses a
real protocol exchange via `/etc/alp/alp.yaml` instead of the `mockSuccess` flag.

# snippet to run this test standalone
```
(cd linux && docker build . -f test/docker-scenarios/happy-path-mocked/Dockerfile -t test --progress=plain)
```
