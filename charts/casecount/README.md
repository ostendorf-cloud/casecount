# casecount

The Casecount API server and web app.

**Homepage:** <https://github.com/ostendorf-cloud/casecount>

## Prepare the namespace

Provision PostgreSQL 18 with the roles in [roles.sql](https://github.com/ostendorf-cloud/casecount/blob/main/build/postgres/roles.sql). Create these Secrets in the release namespace before installation. Keep credentials out of values files and command lines.

| Value | Default key | Consumer |
| --- | --- | --- |
| `api.databaseUrlSecretName` | `url` | API as `casecount_app` |
| `api.accountsDatabaseUrlSecretName` | `url` | Sessions as `casecount_accounts` |
| `api.oidcClientSecretName` | `clientSecret` | Confidential OIDC client |
| `migrate.databaseUrlSecretName` | `url` | Migration Job as `casecount_migrate` |

Copy [minimal-values.yaml](https://github.com/ostendorf-cloud/casecount/blob/main/charts/casecount/ci/minimal-values.yaml) to `crew.yaml` and replace the sample settings. Use an HTTPS origin without a trailing slash for `publicUrl`. Register `<publicUrl>/v1/auth/callback` and `<publicUrl>/v1/oidc/crew/callback` for the authorization code flow with PKCE. The issuer must provide verified email addresses. Set `migrate.ownerEmail` and the initial business name. Before upgrading from the address list, stop all old replicas. Only the migration hook needs the initial owner address.

## Routes and access

Enable either `httpRouteEnabled` with the same `httpRouteParentRefs` or `ingressEnabled` with the same class and TLS settings under both `api` and `app`. Both options default to off. An external proxy can also forward the original Host and path. Send the longer prefix `/v1` to the API, including sign-in and callback. Send `/` to the app for SPA fallback. The public `/config.json` contains the origin and optional legal links.

Keep port 9090 internal. With `networkPolicyEnabled` and an enforcing cluster, only `networkPolicyMetricsFrom` peers can scrape it. An empty list denies all scrapers. Empty `networkPolicyIngressFrom` allows HTTP from any source. Set it to the proxy peers to restrict HTTP. The Helm test can always reach HTTP. The chart leaves egress to the cluster operator.

## Install and upgrade

Set `VERSION` to the verified release version without its leading v. Use a namespace that already contains the Secrets.

```sh
helm upgrade --install casecount oci://ghcr.io/ostendorf-cloud/charts/casecount \
  --namespace casecount --version "$VERSION" --values crew.yaml --wait
helm test casecount --namespace casecount
```

Back up both schemas before upgrading. Run the same commands with the next version. The hook runs migrations before either operation and stops the release on failure. Existing businesses keep their names. Inspect the failed Job before retrying because the next attempt removes it. Restart the affected pods after rotating Secrets.

## Source Code

* <https://github.com/ostendorf-cloud/casecount>

## Requirements

Kubernetes: `>=1.30.0-0`

## Values

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| additionalAnnotations | object | `{}` | Annotations added to the metadata of every resource and of the pods. An annotation of the pod or resource wins on the same key. |
| additionalLabels | object | `{}` | Labels added to the metadata of every resource and of the pods. A label of the pod or of the chart wins on the same key. |
| api.accountsDatabaseUrlSecretKey | string | `"url"` | Key in that Secret. |
| api.accountsDatabaseUrlSecretName | string | `""` | Name of the existing Secret that holds the connection string of the role `casecount_accounts`, which the sign-in uses (`CASECOUNT_ACCOUNTS_DATABASE_URL`). Required. |
| api.affinity | object | `{}` | Affinity of the pod. |
| api.allowedHosts | list | `[]` | Host names the API answers to besides the one of `publicUrl` (`CASECOUNT_ALLOWED_HOSTS`). |
| api.databaseUrlSecretKey | string | `"url"` | Key in that Secret. |
| api.databaseUrlSecretName | string | `""` | Name of the existing Secret that holds the connection string of the role `casecount_app` (`CASECOUNT_DATABASE_URL`). Required. |
| api.hardeningEnabled | bool | `true` | Hardening of the pod and the container: non-root user 65532, read-only root file system, no capabilities, no privilege escalation and the seccomp profile `RuntimeDefault`. With `false` the chart uses `podSecurityContext` and `securityContext` as they are. |
| api.httpRouteAnnotations | object | `{}` | Annotations of the HTTPRoute. |
| api.httpRouteEnabled | bool | `false` | Create a Gateway API HTTPRoute. The chart does not create the Gateway. |
| api.httpRouteParentRefs | list | `[]` | Parent references of the HTTPRoute. Required with `api.httpRouteEnabled`, for example `[{name: gateway, namespace: infra}]`. |
| api.imageDigest | string | `""` | Digest of the API image, for example `sha256:...`. It replaces the tag. |
| api.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the API image. |
| api.imageRepository | string | `"ghcr.io/ostendorf-cloud/casecount-api"` | Repository of the API image. |
| api.imageTag | string | `""` | Tag of the API image. Empty means the `appVersion` of the chart. |
| api.ingressAnnotations | object | `{}` | Annotations of the Ingress, for example the ones of the certificate issuer. |
| api.ingressClassName | string | `""` | Class of the Ingress. Empty uses the default class of the cluster. |
| api.ingressEnabled | bool | `false` | Create an Ingress. |
| api.ingressTlsSecret | string | `""` | Name of the Secret with the TLS certificate. Empty creates no TLS section. |
| api.logLevel | string | `"info"` | Log level: `debug`, `info`, `warn` or `error` (`CASECOUNT_LOG_LEVEL`). |
| api.nodeSelector | object | `{}` | Node selector of the pod. |
| api.oidcClientId | string | `""` | Client ID at the provider (`CASECOUNT_OIDC_CLIENT_ID`). Required. Register both `/v1/auth/callback` and `/v1/oidc/crew/callback` under `publicUrl`. |
| api.oidcClientSecretKey | string | `"clientSecret"` | Key in that Secret. |
| api.oidcClientSecretName | string | `""` | Name of the existing Secret that holds the client secret of the provider (`CASECOUNT_OIDC_CLIENT_SECRET`). Required. |
| api.oidcIssuer | string | `""` | Issuer of the OpenID Connect provider, with `https` (`CASECOUNT_OIDC_ISSUER`). Required. |
| api.oidcName | string | `""` | Label on the sign-in button. Defaults to Keycloak. |
| api.podAnnotations | object | `{}` | Annotations of the pod. |
| api.podLabels | object | `{}` | Labels of the pod, added to the labels of the chart. |
| api.podSecurityContext | object | `{}` | Pod security context. Used only with `hardeningEnabled: false`. |
| api.priorityClassName | string | `""` | Name of the PriorityClass of the pod. Empty sets none. |
| api.replicaCount | int | `1` | Number of API pods. The state is in the database, so more than one works. The rate limits count per pod. |
| api.resources | object | `{}` | Resource requests and limits of the container. Empty by default, for example `{requests: {cpu: 50m, memory: 128Mi}, limits: {memory: 128Mi}}`. |
| api.securityContext | object | `{}` | Container security context. Used only with `hardeningEnabled: false`. |
| api.serviceAccountAnnotations | object | `{}` | Annotations of the ServiceAccount. |
| api.serviceAccountCreate | bool | `true` | Create a ServiceAccount. The pod mounts no token. |
| api.serviceAccountName | string | `""` | Name of the ServiceAccount. Empty means the name of the resources of this component. |
| api.serviceAnnotations | object | `{}` | Annotations of the Service. |
| api.servicePort | int | `8080` | Port of the Service of the API. |
| api.shutdownDrainSeconds | int | `5` | Seconds the server waits between failing `/readyz` and closing the listener (`CASECOUNT_SHUTDOWN_DRAIN_DELAY`), 0 to 60. The pod gets this plus 30 seconds to stop. |
| api.shutdownTimeoutSeconds | int | `15` | Time for active requests to finish after draining, in seconds. |
| api.solobillSecretKey | string | `"connections"` | Key holding the JSON array of connections. |
| api.solobillSecretName | string | `""` | Optional existing Secret for the API's Solobill business connections. |
| api.tolerations | list | `[]` | Tolerations of the pod. |
| api.topologySpreadConstraints | list | `[]` | Topology spread constraints of the pod. |
| api.trustedProxyHeader | string | `""` | Header in which a trusted proxy sends the address of the client, for example `X-Forwarded-For` (`CASECOUNT_TRUSTED_PROXY_HEADER`). Empty uses the address of the connection. |
| app.affinity | object | `{}` | Affinity of the pod. |
| app.behindTlsProxy | bool | `true` | A proxy in front of the web app ends TLS (`STATIC_SERVER_BEHIND_TLS_PROXY`). |
| app.hardeningEnabled | bool | `true` | Hardening of the pod and the container: non-root user 65532, read-only root file system, no capabilities, no privilege escalation and the seccomp profile `RuntimeDefault`. With `false` the chart uses `podSecurityContext` and `securityContext` as they are. |
| app.httpRouteAnnotations | object | `{}` | Annotations of the HTTPRoute. |
| app.httpRouteEnabled | bool | `false` | Create a Gateway API HTTPRoute. The chart does not create the Gateway. |
| app.httpRouteParentRefs | list | `[]` | Parent references of the HTTPRoute. Required with `app.httpRouteEnabled`, for example `[{name: gateway, namespace: infra}]`. |
| app.imageDigest | string | `""` | Digest of the web app image, for example `sha256:...`. It replaces the tag. |
| app.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the web app image. |
| app.imageRepository | string | `"ghcr.io/ostendorf-cloud/casecount-app"` | Repository of the web app image. |
| app.imageTag | string | `""` | Tag of the web app image. Empty means the `appVersion` of the chart. |
| app.imprintUrl | string | `""` | Address of the imprint, which the web app links. Empty means no link. |
| app.ingressAnnotations | object | `{}` | Annotations of the Ingress, for example the ones of the certificate issuer. |
| app.ingressClassName | string | `""` | Class of the Ingress. Empty uses the default class of the cluster. |
| app.ingressEnabled | bool | `false` | Create an Ingress. |
| app.ingressTlsSecret | string | `""` | Name of the Secret with the TLS certificate. Empty creates no TLS section. |
| app.nodeSelector | object | `{}` | Node selector of the pod. |
| app.podAnnotations | object | `{}` | Annotations of the pod. |
| app.podLabels | object | `{}` | Labels of the pod, added to the labels of the chart. |
| app.podSecurityContext | object | `{}` | Pod security context. Used only with `hardeningEnabled: false`. |
| app.priorityClassName | string | `""` | Name of the PriorityClass of the pod. Empty sets none. |
| app.privacyUrl | string | `""` | Address of the privacy notice, which the web app links. Empty means no link. |
| app.replicaCount | int | `1` | Number of web app pods. |
| app.resources | object | `{}` | Resource requests and limits of the container. Empty by default, for example `{requests: {cpu: 50m, memory: 128Mi}, limits: {memory: 128Mi}}`. |
| app.securityContext | object | `{}` | Container security context. Used only with `hardeningEnabled: false`. |
| app.serviceAccountAnnotations | object | `{}` | Annotations of the ServiceAccount. |
| app.serviceAccountCreate | bool | `true` | Create a ServiceAccount. The pod mounts no token. |
| app.serviceAccountName | string | `""` | Name of the ServiceAccount. Empty means the name of the resources of this component. |
| app.serviceAnnotations | object | `{}` | Annotations of the Service. |
| app.servicePort | int | `8080` | Port of the Service of the web app. |
| app.tolerations | list | `[]` | Tolerations of the pod. |
| app.topologySpreadConstraints | list | `[]` | Topology spread constraints of the pod. |
| fullnameOverride | string | `""` | Replaces the base name of every resource. |
| imagePullSecrets | list | `[]` | Names of existing image pull Secrets, for example `[{name: registry-pull}]`. |
| migrate.businessName | string | `""` | Required name of the initial business. |
| migrate.databaseUrlSecretKey | string | `"url"` | Key in that Secret. |
| migrate.databaseUrlSecretName | string | `""` | Name of the existing Secret that holds the connection string of the owner of the database (`CASECOUNT_MIGRATE_DATABASE_URL`). Required. |
| migrate.deadlineSeconds | int | `240` | Seconds the Job may run. Keep it below the timeout of Helm, which is 5 minutes by default. |
| migrate.ownerEmail | string | `""` | Verified address of the first owner (`CASECOUNT_OWNER_EMAIL`). Required. |
| migrate.resources | object | `{}` | Resource requests and limits of the container of the Job. |
| nameOverride | string | `""` | Replaces the chart name in resource names. |
| networkPolicyEnabled | bool | `false` | Create a NetworkPolicy for the API and the web app. The policies limit ingress only. |
| networkPolicyIngressFrom | list | `[]` | Peers that may reach the HTTP port, in the form of `NetworkPolicy` `from` entries. Empty allows every source. |
| networkPolicyMetricsFrom | list | `[]` | Peers that may reach the metrics port of the API, in the form of `NetworkPolicy` `from` entries. Empty creates no rule for the port, so no source may reach it. |
| publicUrl | string | `""` | Required origin for the browser and API. HTTPS without a path. HTTP is for loopback tests only. Omit the default port (443 for HTTPS, 80 for HTTP). |
