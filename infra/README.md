# Conn on Cloud Run + Neon

A public Conn server for demos: `conn server` with Conn Lab on Cloud Run
(scales to zero), PostgreSQL on Neon's free plan. Expected cost is $0 within
the Cloud Run, Artifact Registry, and Secret Manager free tiers.

| Resource                                                                    | What                                                                                                       |
| --------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| Artifact Registry `conn`                                                    | Images; keeps the 3 newest                                                                                 |
| Service account `conn-server`                                               | Runtime identity; reads only its 3 secrets                                                                 |
| Secrets `conn-database-url`, `conn-github-client-secret`, `conn-secret-key` | Filled by `deploy.sh`, never by Terraform, so values stay out of state                                     |
| Cloud Run job `conn-migrate`                                                | Runs `conn-migrate up`; executed on every image change, before the service                                 |
| Cloud Run service `conn`                                                    | `conn server`, public, `/readyz` startup probe, 0–2 instances, 60-minute request timeout for the live feed |
| Budget (optional)                                                           | Alerts at 50/90/100%                                                                                       |

## One-time setup

1. **Neon.** Create a project (Postgres 18, region AWS us-east-1 to sit near
   `us-east1`). Copy the **direct** connection string: untick _Connection
   pooling_. conn server holds a `LISTEN` connection that a pooler drops.
2. **Google Cloud.** A project with billing enabled, then:

   ```sh
   gcloud auth login
   gcloud auth application-default login
   cp infra/terraform.tfvars.example infra/terraform.tfvars   # fill project_id
   ```

3. **GitHub OAuth app** for this deployment (separate from your local one),
   with **Enable Device Flow** ticked. Its callback URL is
   `https://conn-<PROJECT_NUMBER>.<region>.run.app/v1/auth/github/web/callback`;
   `terraform output oauth_callback_url` prints it after the first run. Put the
   client ID in `terraform.tfvars`.

## Deploy

From Git Bash or any POSIX shell, with Docker running:

```sh
infra/deploy.sh
```

The first run creates the registry and secrets, asks for the Neon connection
string and the GitHub client secret (hidden input, sent straight to Secret
Manager), generates `CONN_SECRET_KEY`, then builds, pushes, migrates, and
deploys. Later runs build and roll out the current commit. Change a secret
with `infra/deploy.sh --secrets`, then deploy again.

Point the CLI and Kiro at it with `CONN_SERVER_URL=<url>`.

## Notes

- **Cold starts.** After about 15 idle minutes Cloud Run stops the instance and
  Neon suspends after 5; the next visit takes a few seconds while both wake.
- **Bridges.** Slack and Discord delivery runs inside the server, so with
  request-based billing it advances only while an instance is up.
- **Cost guard.** An open Lab tab keeps its live-feed request, and so an
  instance, running. Set `billing_account_id` for a budget alert.
- **Local image test.** `docker build -t conn .`, then run `/conn-migrate up`
  and the default command against any PostgreSQL 15+ (see the Dockerfile).
  In Git Bash, set `MSYS_NO_PATHCONV=1` so `/conn-migrate` is not rewritten.
- **Tear down.** `terraform -chdir=infra destroy -var image=`; the Neon project
  is deleted from Neon's console.
