# SMS OTP through Ferzz

Phone OTP uses the existing HTTP endpoints and RabbitMQ SMS queue. The API
generates the code, stores it in Redis and queues the existing `SMSPayload`.
The SMS worker checks that the code is still current, then submits it to
`POST https://gateway.ferzz.ir/send` with `action: "sms"`.

Email delivery and the frontend request/response shapes are unchanged. No
database migration, additional SDK or new public endpoint is required.

## Configuration and activation

Add the same settings to the API and SMS worker environments:

```dotenv
FERZZ_ACCESS_TOKEN=your-real-access-token
FERZZ_REQUEST_TIMEOUT=10s
OTP_DIGITS=5
OTP_TTL=3m
OTP_VERIFIED_TTL=15m
```

Only `FERZZ_ACCESS_TOKEN` is new and required for real SMS delivery; the timeout
defaults to ten seconds. An empty token leaves the other application features
available, but phone OTP requests return the existing `500 INTERNAL_SERVER_ERROR`
instead of claiming that an unsent message was sent. The SMS worker requires
the token to start consuming. There is no mock SMS fallback.

Create an active SMS service and access token in Ferzz first. The service must
have sufficient credit. Track the token's expiry in the provider panel. Do not
commit the token or put it in Bruno, the frontend, screenshots or API responses.
Bootstrap JSON excludes it; provider error messages do not log the token, OTP,
recipient or arbitrary response bodies.

Restart the API and SMS worker after changing their environment. The worker
needs the same Redis host, password and database number as the API, as well as
the existing RabbitMQ configuration. Start local dependencies as usual, then:

```sh
# Terminal 1, from this branch's project root
go run ./cmd/app

# Terminal 2, from the same directory/environment
go run ./cmd/worker/sms
```

`make workers` also starts the SMS worker alongside the email worker. For a
deployment, put the token in both workloads' environment secrets and restart
both workloads. Docker images already load `.env.example` and support process
environment overrides. This change does not modify Compose, queue topology or
the deployment's RabbitMQ settings.

## Frontend flow

1. Send `POST /api/v1/auth/otp/send` with `{"identifier":"09123456789"}`.
   Include the existing captcha headers if captcha is enabled.
2. The existing `200` response contains `expires_in_seconds` and `message`.
   It means the code was stored and queued, not that the handset has received
   the SMS. Async provider failures are visible in worker logs and Ferzz's panel.
3. Receive the real SMS, then send `POST /api/v1/auth/otp/verify` with the
   **same original identifier** and `{"code":"12345"}` alongside it.
4. Verification still happens in Redis. A correct code is consumed and the
   existing verified flag is set for registration, OTP login or password reset.

For Iranian mobiles, `09123456789`, `989123456789`, `+989123456789` and
`00989123456789` are supported; Persian/Arabic digits are accepted. International
numbers can use country-code-prefixed digits, `+` or `00`. Only the outbound
gateway number is normalized. Existing stored account phone numbers and cache
identifiers are not rewritten; use the same identifier spelling through the
send/verify/register/login flow. SMS codes must be 4-8 digits to fit the existing
verification endpoint; five digits remains the default.

Use Auth / Send OTP (Phone) and Verify OTP in Bruno. In Verify OTP, replace the
email identifier in the example with the same phone number used for sending.
The provider access token never belongs in either request.

For client-side throttling, `POST /api/v1/auth/otp/send` enforces **Standard Rate Limiting** (`429 RATE_LIMIT_EXCEEDED` with `Retry-After`, no PoW challenge), while `POST /api/v1/auth/otp/verify` enforces **Proof-of-Work (PoW) + Standard Rate Limiting** (`423 POW_CHALLENGE_REQUIRED` / `422 POW_CHALLENGE_INVALID` and `429 RATE_LIMIT_EXCEEDED`; see `bruno/Rate Limiter (PoW)`).

## Error handling and retries

| Failure | Handling |
| --- | --- |
| Invalid phone syntax | API returns `400 BAD_REQUEST` before storing or queuing. |
| Rate limit exceeded (`otp/send` or `otp/verify`) | API returns `429 RATE_LIMIT_EXCEEDED` with `Retry-After` (seconds). Wait before retrying. |
| PoW challenge required / invalid (`otp/verify`) | API returns `423 POW_CHALLENGE_REQUIRED` or `422 POW_CHALLENGE_INVALID` with a `challenge`; solve and retry with `X-PoW-*` headers. |
| Missing token or publisher, incompatible OTP length | API returns `500 INTERNAL_SERVER_ERROR` before storing or queuing. |
| Redis/publish failure | API returns an error rather than a false success. |
| Missing, consumed, expired or superseded OTP at processing time | Worker acknowledges and skips it without contacting Ferzz. |
| Invalid queue payload or permanent provider rejection (e.g. invalid token/service, no credit, invalid code) | Uses the existing broker rejection/dead-letter behavior, without retrying that payload. |
| Network failure, HTTP 408/429 or 5xx | Uses the existing bounded SMS retry policy. Each attempt rechecks Redis and remaining lifetime. |

The provider timeout is also bounded by the remaining OTP TTL. Success means
Ferzz accepted the request; final delivery can still be Pending or Failed in
its reports. The current broker uses its configured retry delay, not Ferzz's
`Retry-After` header. HTTP timeouts have an uncertain delivery outcome, and the
provider's documented send API exposes no idempotency key; a retry/redelivery
can therefore send the same still-valid code more than once. No new code is
generated in the worker.

## Verification

```sh
go test ./bootstrap ./pkg/phone ./internal/infrastructure/sms ./internal/application/service ./cmd/worker/sms
```

Tests use a local HTTP server with a dummy access token. The HTTP flow test runs
the existing API handlers, OTP service, worker handler and Ferzz client together,
with in-memory queue/cache substitutes. They cover the actual
provider JSON contract, leading-zero codes, number normalization, configuration,
secret-safe errors, timeout/cancellation, redirects, provider error classification,
queue lifetime/routing, stale-code suppression and the existing verification flow.
They do not send paid SMS or require a real Ferzz access token. Complete a live
send/verify test on your own number after adding the real key.

Provider reference: https://docs.ferzz.ir/ (Services > SMS and Send API).
