# Cloudflare Tunnel

This configuration is for a separately authorized deployment. Local builds require no DNS, account or tunnel. Publishing a tunnel route changes public access.

## Remotely managed tunnel

1. Prepare the Linux host and `.env` using [deployment.md](deployment.md). Confirm the domain is already active on Cloudflare. Supply `PENGGIT_PUBLIC_URL=https://git.pikastudio.org`, working STARTTLS SMTP details and a dedicated `CLOUDFLARE_TUNNEL_TOKEN`. Never commit the real file. Keep the token out of URLs and command arguments. Follow [Cloudflare's token handling guidance](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/configure-tunnels/remote-tunnel-permissions/).
2. In Cloudflare's tunnel dashboard, configure a published application route for `git.pikastudio.org` with service `http://penggit:8080`. Preserve the original Host header and all paths. The dashboard can create the proxied DNS record. For manual DNS use a proxied CNAME from `git` to `<tunnel-uuid>.cfargotunnel.com` in the same account after checking for conflicts. Do not publish the origin address. No API or raw hostname is required.
3. Require HTTPS at the edge and confirm certificate coverage. The client uses HTTPS, the connector uses an encrypted outbound tunnel and its final HTTP hop is on a dedicated private Docker network on the same machine. Allow connector DNS resolution and outbound QUIC or TCP on port 7844. Do not open inbound application ports. For a connector on another host, use a private authenticated TLS hop with certificate validation.
4. Configure the Git restrictions below **before** enabling traffic. Run these commands only after launch approval.

```sh
docker compose -f docker-compose.yml -f deploy/cloudflare/compose.yml config --quiet
docker compose -f docker-compose.yml -f deploy/cloudflare/compose.yml up -d --build
docker compose -f docker-compose.yml -f deploy/cloudflare/compose.yml ps
```

Use the same two files for future operations. The production overlay removes host port publications, adds a connector with restart policy and waits for application health. Confirm the connector is healthy in Cloudflare, check `/healthz` and use `git ls-remote`, public clone, authenticated private clone and push on a disposable repository. Confirm invalid credentials return HTTP 401 without an HTML challenge. No live route is tested by local builds. The separate [example ingress file](../deploy/cloudflare/config.example.yml) is only for operators using locally managed tunnels and mounted credentials instead of the dashboard.

## Preserve Smart HTTP

* Use a cache bypass rule for the entire hostname. Preserve query strings, `Authorization`, `WWW-Authenticate`, `Git-Protocol`, binary content types, status codes and bodies. Disable response transformations and HTML injection. Never cache authenticated responses.
* Match Git traffic with `http.host eq "git.pikastudio.org" and http.request.uri.path contains ".git/"`. Allow GET discovery at `info/refs?service=git-upload-pack` and `info/refs?service=git-receive-pack`, plus POST to both service paths. Avoid redirects, browser-only Access login pages, CAPTCHA and managed challenges on those paths. Keep abuse controls, use machine-readable rejection where possible, and account for multiple discovery and transfer requests per operation. Scope any WAF exception narrowly. Check for account-wide bot policies that cannot be skipped.
* Keep chunked transfer enabled. Do not inject a buffering proxy. If an extra HTTP reverse proxy is used, pass the original Host, protocol headers, query and body through unchanged. Support HTTP/1.1 streaming in both directions. Set its limits no lower than the advertised server limits. Never trust client-provided proxy IP headers on an unprotected origin.

## Limits

Cloudflare's [413 reference](https://developers.cloudflare.com/support/troubleshooting/http-status-codes/4xx-client-error/error-413/) lists 100 MB for Free and Pro, 200 MB for Business and up to 5 GB for Enterprise. A zone can have a lower limit. Recheck the effective limit before launch. PengGit defaults to 94,371,840 bytes per push and 52,428,800 bytes per blob. Multiple objects, incompressible data and protocol overhead can exceed the request ceiling even when each file fits. Lower `PENGGIT_PUSH_BYTES` to fit the actual edge limit. Over-limit requests can be rejected with 413 before reaching the service. Push smaller batches of history in separate Git operations. Splitting commits within one push does not split the request.

Cloudflare's [connection limits](https://developers.cloudflare.com/fundamentals/reference/connection-limits/) list CDN proxy read and write timeouts of 125 and 30 seconds and explicitly describe a second tunnel timeout layer. The shorter applicable limit wins. A slow pack or pre-receive check can produce HTTP 524. Increasing only the server timeout cannot remove edge limits. Check the actual remote ref with `git ls-remote` before retrying after a timeout. Validate worst-case pack sizes and throughput on a staging route before publishing upload targets.
