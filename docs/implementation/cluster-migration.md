# Migration to the Scouterna Kubernetes cluster

Status: **phase 1 implemented, not released**. Written 2027-01-01 for Scoutrustning 1.1.0, checked against `Scouterna/azure-webservices` at commit `ef320e9` (2026-12-29). It replaces an earlier plan from 2026-11-27.

The goal is to move Scoutrustning from Docker Compose behind Caddy to the shared cluster, using its Postgres, Grafana, monitoring and backups.

## Target

Platform project name: `proj-scoutrustning`. The namespace and database in each environment are both named `proj-scoutrustning-<env>`.

| Env | Host | Data | Version |
|---|---|---|---|
| prod | `scoutrustning.se`, `utrustning.malarscouterna.se` | moved from the current server | pinned release |
| demo | `demo.scoutrustning.se` | reseeded | same release as prod |

Three repositories are involved:

| Repository | Holds | Who merges |
|---|---|---|
| `malarscouterna/scoutrustning` | the app and its images | us |
| `malarscouterna/scoutrustning-gitops` (new, public) | deployments, ingress, sealed secrets, dashboard | us |
| `Scouterna/azure-webservices` | namespaces, access, databases, ArgoCD registration | the infra team |

## Decisions

Agreed:

- Cloudflare is set to DNS only for all three hosts. The cluster issues the certificates.
- Production changes only when a pull request is merged.
- Demo is reseeded, not migrated.
- Demo moves first and proves the setup before prod.
- There is no staging environment and no copy of prod outside prod. Migrations are tested on real data by an automatic check before each prod deploy.
- A test site for unreleased work is deferred, see [Later](#later---test-site).

Changed since the November plan, **to be confirmed**:

| Topic | November | Now | Why |
|---|---|---|---|
| Photo storage | `disk-*` volume | `files-shared` volume | The platform asks projects to avoid disks. Photos are small and rarely written. |
| Staging | anonymised copy of prod | replaced by the migration check | Much less to build and maintain. |
| Databases | staging on its own server | all on the shared server | The prod dump is about 220 KB. |
| Alerts | needed infra work | on by default | Project alerts now go to Slack `#webservices-project-alerts`. |

## Phase 1 - App changes

- [x] Copy `docs/guide.md`, `docs/gdpr.md` and `docs/gchat-manager-guide.md` into the production web image. The current server gets them as manually copied files next to the released images. The cluster has no such files, so `/guide`, `/gdpr` and `/docs/gchat` would break there.
- [x] Handle `SIGTERM` in `api/cmd/server/main.go`. It only listens for interrupt, so a container stop kills the API without a clean shutdown (seen with 1.1.0: exit code 143, no shutdown log).
- [x] Add `/metrics` to the API. The web proxy only forwards `/api/*`, so it is not public.
- [x] Add an unauthenticated `/healthz` to the web app for health checks.
- [x] Let `dev-seed.sh` run against something other than Docker Compose, for seeding demo.
- [x] Add a `migrate` command to the API that runs the migrations and exits. Starting the whole API against a copy of prod could send real reminders.
- [ ] Release this. It is the first version that can be deployed to the cluster.

## Phase 2 - Platform onboarding

One pull request to `azure-webservices`, following its `docs/onboarding.md`:

- [ ] Namespaces for demo and prod, from the template.
- [ ] `developer-rbac.yaml` and `argocd-status-rbac.yaml` for the GitHub team.
- [ ] Databases: `scripts/new-project-db.sh proj-scoutrustning demo prod`.
- [ ] The AppProject `k8s/argocd/projects/proj-scoutrustning.yaml`.
- [ ] `gitops.yaml`, **only once the GitOps repo has content**, otherwise ArgoCD reports an error. Both environments are automated.

The GitHub team must be in the **Scouterna** organisation, and so must its members. Access matches the team's display name exactly, including capitals, and a mismatch gives no error.

## Phase 3 - GitOps repository

- [ ] API: **one replica**, strategy `Recreate`, since migrations and the reminder job run inside it. Leave `replicas` out of the manifest, otherwise ArgoCD undoes a manual scale to 0.
- [ ] Web: one replica, `API_URL=http://api:8080`.
- [ ] Both run as non-root with a read-only filesystem and a writable `/tmp`. The 1.1.0 API started and migrated an empty database this way; web is not tested.
- [ ] `files-shared` volume for `/data/images`. Production has 2.1 MB of images today; start at 5 GiB, it can be expanded.
- [ ] Test photo upload and the square variant on that volume, running as non-root. Creating a square variant sets file permissions, which shared file storage may refuse.
- [ ] `TZ=Europe/Stockholm`, otherwise reminders go out at the wrong hour.
- [ ] Set `PROD_URL` and `DEMO_URL` on web.
- [ ] Network policy: only web and monitoring may reach the API. Demo accepts a persona header in place of a login, so this matters most there.
- [ ] Ingress with a separate certificate per host, so one host's DNS cannot block the other.
- [ ] `ServiceMonitor` labelled `release: kps`, and a Grafana dashboard whose `grafana_folder` equals the namespace.
- [ ] Demo: mount `dev-personas.json` and set `DEMO_MODE` in both containers. Without it the API sends real notifications.
- [ ] Prod: the migration check (phase 5).

## Phase 4 - Secrets and login

Secrets are sealed with `kubeseal` and the platform's public certificate, and committed in sealed form.

| Value | prod | demo |
|---|---|---|
| `SETTINGS_ENCRYPTION_KEY` | **reuse the current one** | new |
| `INSTANCE_ID` | reuse | new |
| `AUTH_SECRET` | new is fine, everyone logs in again | new |
| `AUTH_KEYCLOAK_SECRET` | reuse | reuse |
| `SMTP_DEFAULT_*`, `ADMIN_EMAIL` | reuse | leave out |

- [ ] Check in Keycloak that the redirect URIs for all three hosts are registered. They should be, since the addresses do not change.
- [ ] Compare the issuer, client ID and `JWKS_URL` with the current production `.env`. The defaults in `gen-env.sh` point to `dev.id.scouterna.se`.

## Phase 5 - Demo and migration check

### Demo

- [ ] Seed demo on the cluster, then switch its DNS.
- [ ] Check login, the persona switcher, a booking, and photo upload including the square variant.

### Migration check

A job that ArgoCD runs in the prod namespace before each prod deploy (a `PreSync` hook):

1. Start a temporary Postgres inside the job.
2. Copy the prod database into it. Prod is only read.
3. Run the **new** version's `migrate` command on the copy.
4. Compare row counts before and after, and write the result to the log. Counts only, no content.
5. Throw the copy away.

If a step fails, ArgoCD stops and prod stays on the old version. A lower row count is reported but does not stop the deploy, since a migration may remove rows on purpose.

The check finds migrations that fail on real data. It does not find a page that breaks on unusual old data.

- [ ] Prove that it blocks: run it once with a migration that is made to fail.

## Phase 6 - Production cutover

Before the day:

- [ ] Demo has run on the cluster for a few days without problems. Demo sends no booking emails, so email is tested for the first time in prod (step 7).
- [ ] Lower the DNS TTL to 300 seconds at least a day ahead.
- [ ] Rehearse the restore into prod with a recent backup. A restore from the old server replaces everything, so it can be repeated. **Keep the API at 0 and only run `migrate`**: a started API sends real reminders and archive warnings while the old server does the same.

On the day. Expect downtime from step 1 until DNS and certificates are in place:

1. Stop `web` and `api` on the old server and take a final backup of the database, images and `.env`.
2. Scale prod on the cluster to 0. Empty the database and restore the dump **as the app's own role**, with `--no-owner --no-privileges`.
3. Copy the images into the volume.
4. Start the API and check the log for `migrations applied`. An older dump is upgraded automatically.
5. Compare row counts and the number of image files with the old server.
6. Switch both prod hosts to the cluster in Cloudflare, DNS only. The platform's address is `ip1.ws.scouterna.net`.
7. Check certificates, login on both hosts, a booking, an image and an email.

**Rollback:** point DNS back and start the old server. Anything entered on the cluster after the switch is lost, so decide quickly. Keep the old server untouched for at least two weeks.

## Phase 7 - Monitoring and backups

- [ ] Check that metrics, logs and the dashboard show up in Grafana. All Scouterna organisation members can read the logs, so they must not contain personal data. The API masks email addresses, but member numbers are logged.
- [ ] Join `#webservices-project-alerts`. The infra team does not act on project alerts.
- [ ] Confirm that the nightly backup includes the image volume. It is only backed up while the API is running.
- [ ] Ask infra for a test restore of the image volume.
- [ ] Update `README.md` and `SPEC.md`, then retire the old server.

Database backups are kept for 90 days with point-in-time recovery. Namespace and image backups are kept for 14 days, plus a weekly full backup for 90 days.

## Release flow afterwards

1. Merge and publish a release. Its images are built.
2. A pull request with the new version for prod and demo is opened in the GitOps repo.
3. Merging it runs the migration check. If it passes, prod is updated.
4. To go back, revert the pull request. If the release changed the database in a way the old version cannot handle, the database must be restored too. Point-in-time recovery covers this, but the restore is done by infra.

## To do outside the code

- [ ] Confirm the changed decisions above.
- [ ] Create the GitHub team in the Scouterna organisation and note its exact display name.
- [ ] Create `malarscouterna/scoutrustning-gitops` as a public repository.
- [ ] Tell the infra team in Slack `#webservices` that this is coming.
- [ ] Save the current `.env` in a password manager.

## Later - test site

Deferred until there is a need. Nothing in the move has to be redone to add it: one more namespace, database, ArgoCD entry, hostname and login redirect.

The idea: `test.scoutrustning.se`, where we and invited testers try work that is not released yet.

- Off by default. Started and stopped from GitHub Actions in the GitOps repo, with a choice of branch or version.
- Real ScoutID login with made-up data from `dev-seed.sh`, which is emptied and reseeded when needed.
- All email is caught in a Mailpit mailbox only we can see. With made-up data, notifications would be misleading, and many go to whole groups.
- Needs images built for branches. Today only releases are built.
