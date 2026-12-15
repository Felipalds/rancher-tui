# AWS CLI profile authentication

**Status:** Partially implemented — code and tests done; not yet verified against live AWS, and the legacy CLI `create` path does not support profiles.

## Behavior

A cloud credential (`cloud-credentials.yaml`, `aws` entry) authenticates in one of two ways:

- **Access key pair:** `access_key` + `secret_key`, as before.
- **AWS CLI profile:** `profile: <name>`. Any profile type the AWS CLI resolves works (SSO, temporary credentials with a session token, static keys, assume role, credential_process).

The two are exclusive. A credential with a profile must not set keys, and a credential without a profile must set both keys. The rule lives in `credentials.ValidateAuth` and is reused by the AWS provider's config validation.

With a profile, the generated OpenTofu provider block uses `profile = "<name>"` and omits `access_key` / `secret_key`. The profile is resolved from the credential at deploy time; saved clusters keep only the credential reference, never the profile or keys.

## Session pre-check

Before OpenTofu starts, a deploy with a profile runs:

```
aws sts get-caller-identity --profile <name>
```

- Success: the deploy continues.
- Failure: the cluster is marked `failed`, and the log shows `AWS profile "<name>" has no valid session: <last line of the CLI output>`. The message names no login command, because the cause depends on the profile type.
- `aws` CLI not on `PATH`: the check is skipped, and any credential problem surfaces later as an OpenTofu error.
- The call is bounded to 30 seconds and is tied to the deployment context: aborting or deleting the cluster stops it at once, and the cluster is marked `aborted`, not `failed`.

The check runs in `deployCluster`, so both new deploys and saved-cluster deploys are covered.

## Pending

- Verify a real SSO profile with an expired session, and a temporary-credential profile with an expired session token, to confirm the pre-check fails and the OpenTofu path is not reached.
- The legacy CLI `create` command (`main.go` → `internal/tui/form.go` → `config.FromLegacyConfig`) still supports only access keys. See the `legacy-path-sso` issue draft.
- No test covers the credentials form (`credentialsform.go`) or the create form changes.
