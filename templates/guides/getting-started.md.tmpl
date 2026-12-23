---
page_title: "First plan and authentication"
description: "Connect to MTN Cloud and list visible groups without creating infrastructure."
---

# First plan and authentication

## Choose one sign-in method

Use the final HTTPS console URL for your tenant. Set `MTN_CLOUD_URL` if
you use a different console from `https://console.cloud.mtn.ng`. Keep
certificate verification enabled. Clear credentials for other methods
from the environment and provider configuration.

| Method | Environment variables | When a request returns HTTP 401 |
|---|---|---|
| Token file | `MTN_CLOUD_TOKEN_FILE` | The provider rereads the file and retries once if the token changed. |
| Static token | `MTN_CLOUD_TOKEN` | Supply a new token and rerun the command. |
| Password | `MTN_CLOUD_USERNAME` and `MTN_CLOUD_PASSWORD` | The provider signs in again. |

For a token file, save one short-lived bearer token outside the repository.
Restrict read access to your account and replace the file atomically before
expiry. For separate tenants, use aliased providers and separate credentials.

## List visible groups

Save this as `main.tf` in an empty directory. The example uses a token file
and selects the v0.6 release line starting at v0.6.4.

```terraform
terraform {
  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = "~> 0.6.4"
    }
  }
}

provider "mtncloud" {}

data "mtncloud_groups" "visible" {}

output "groups_by_id" {
  value = { for group in data.mtncloud_groups.visible.groups : group.id => group.name }
}
```

Replace the path and run the following commands from that directory.

```sh
unset MTN_CLOUD_TOKEN MTN_CLOUD_USERNAME MTN_CLOUD_PASSWORD
export MTN_CLOUD_TOKEN_FILE=/absolute/path/to/mtn-token
terraform init
terraform validate
terraform plan
```

## Check the result

Look for `groups_by_id` under **Changes to Outputs**. Match the group IDs
and names to your tenant in MTN Cloud. This plan should propose no managed
resource changes. You can stop without running `terraform apply`.

- **Empty result** — Confirm that the account can list groups in the intended tenant.
- **HTTP 401** — Check the token expiry, file path and permissions.
- **HTTP 403** — Check the [denied request](recovery.md#troubleshooting-http-403) before retrying.

Keep state and saved plans in access-controlled storage. CLI redaction
does not remove sensitive values from state. To manage an existing VM,
start with [importing selected settings](adoption.md).

## Production checklist

Use the inventory plan to establish visibility before giving a deployment
runner permission to write. The example above stays on v0.6. The billing
and readiness controls below require the v0.7 candidate or a release that
includes them. Follow the [upgrade guide](upgrading.md) separately.

1. **Identify the target.** Confirm the tenant ID independently and set
   `expected_tenant_id` on each provider configuration used by the deployment.
   Match the project, network and group IDs to the approved environment.
2. **Protect state.** Use a backend with access controls, encryption,
   locking and recoverable versions. Assign one owner per resource. Keep
   the dependency lock file under version control.
3. **Check capacity and cost.** Confirm quota, approved cost and an operator
   who can remove each billable object. Review [invoice limits](billing.md)
   and [support levels](support.md#support-levels). Reject a rollout that
   depends on unverified behavior until you test it in your environment.
4. **Review the plan.** Start with one disposable deployment. Inspect each
   delete or replacement and the impact on dependants. Keep the approved
   plan private. Replan after changing credentials, scope or configuration.
5. **Validate service and cleanup.** Test the application from allowed and
   denied sources. Run `terraform plan -detailed-exitcode` after convergence.
   Expect exit 0. Investigate exit 2 (changes) or 1 (error). Rehearse
   cleanup and verify that MTN removed each temporary object by ID.

## Reference architecture for private HTTP

A private client reaches a load balancer on TCP 80. The listener sends
connections to a round-robin pool with two web servers on port 8080.
A monitor checks backend availability. No public address is required.

```text
Private client ──► Private VIP :80 ──► Pool ──┬──► web-a :8080
                                              └──► web-b :8080
```

Use the [private load balancer tutorial](private-load-balancing.md) with
disposable backends. Review default group rules and restrict backend
access to the intended clients and probes. This exercise uses plaintext
HTTP and synthetic content. Plan transport protection before carrying
sensitive traffic.

Verify both backend labels, stop one server, check that the other serves
requests after health checks converge, then restore it and repeat in the
other direction. Measure failed requests during each transition. An
online monitor alone cannot establish application availability. Remove
the load balancer components and independently clean up any servers and
networking created outside the tutorial.
