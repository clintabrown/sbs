# Run the service with TLS

The API serves HTTPS when `TLS_CERT_FILE` and `TLS_KEY_FILE` are set. The Docker stack sets both. Local certificates come from `mkcert`.

## 1. Trust the local certificate authority

1. Install `mkcert`. See the mkcert project page for your platform.
2. Run `make certs`.

The target runs `mkcert -install`. This command adds a local certificate authority to the host trust stores. It writes three files to `certs/`:

- `localhost.pem`: the server certificate.
- `localhost-key.pem`: the server private key.
- `rootCA.pem`: the certificate authority, for clients inside containers.

Docker Compose mounts the three files as read-only secrets at `/run/secrets/`. The service runs as a non-root user and can read them there.

Firefox keeps its own trust store. Enable "enterprise roots" there if you use Firefox.

## 2. Run the stack

1. Run `make up`.
2. Open https://localhost/health.

The API listens on port 8443 in the container. Docker maps it to port 443 on the host, because a non-root process cannot bind port 443.

## 3. Fix a client that does not trust the certificate

Some clients have their own trust store. Use the certificate authority file for one request:

```sh
curl --cacert certs/rootCA.pem https://localhost/health
```

Node does not read the system store. Set `NODE_EXTRA_CA_CERTS=certs/rootCA.pem`.

## 4. Renew the certificates

The certificates expire. Delete the `certs/` directory and run `make certs` again.

## Without TLS

The API uses plain HTTP when both variables are empty. This is the default in `internal/config`. Use port 8080 and remove the two variables from `compose.yaml`.
