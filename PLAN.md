# Cast AI Grafana release plan

The preview includes Organization Cost, Savings, Cost Allocation, Resource Efficiency, Reliability, and Workload Optimization. Cluster-to-workload navigation, namespace and equality-label filters, workload cost attribution, and WOOP recommendations already work locally. The following phases build on that baseline.

| Order | Deliverable | Acceptance criteria |
| --- | --- | --- |
| 1. Realized Savings | Rename the Savings dashboard while retaining its UID. Match the console's realized savings report for organization, dates, pricing basis, actual cost, baseline, and node and workload autoscaler savings. Show hibernation separately. Confirm cluster filtering and investigate whether a supported API returns realized savings by workload. | Reconcile a closed period and a partial period against the console at displayed precision. Record supported attribution levels. Publish workload-level realized savings only when a source supplies that measure. Keep WOOP recommendation estimates labeled as estimates. |
| 2. Spend-change investigation | Compare two equal-length periods. Rank workloads by dollar change and show spend in both periods. Join by cluster, namespace, kind, and name across both periods so new and disappeared workloads are included. Open historical cost detail directly from the ranked row. | A FinOps user can identify the largest increase and quantify it without knowing the workload name. Validate new, deleted, and zero-baseline workloads. Explain the difference between attributed workload totals and cluster spend when idle or shared costs are present. |
| 3. Workload operations | Verify the supported workload reliability and WOOP event APIs. Add application and policy-change markers to workload resource history. Add request rate, errors, and latency at the finest verified scope. | An engineer can follow an incident from cluster to workload and compare a change timestamp with resource and service metrics for the same window. Show metric scope and distinguish no traffic, delayed samples, and disabled collection. If workload telemetry is unavailable, explicitly scope the release to cluster reliability. |
| 4. Setup and navigation | Check report access during setup, fix credential persistence across provisioning restarts, and add cluster- and namespace-scoped label suggestions. Preserve data source, time, and filters across links. | A new admin with a valid key reaches a populated dashboard within five minutes. Test two data source instances, copied links, historical-only namespaces, keyboard navigation, denied access, key rotation, and restart. |
| 5. Release candidate | Test signed release artifacts on supported Grafana versions and architectures, including self-hosted and Grafana Cloud. Verify upgrade and dashboard re-import behavior with customized dashboards. Prepare reviewer access, catalog assets, troubleshooting guidance, and support ownership. | A FinOps user and an on-call engineer complete the phase 2 and 3 tasks without coaching. Resolve incorrect totals, cross-organization navigation, lost credentials, and setup blockers before GA. Confirm catalog installation with the published artifact. |

Start Grafana commercial signing and catalog coordination alongside phase 1. Begin the credential-persistence fix as soon as the provisioning restart can be reproduced. Treat Grafana review time as an external calendar dependency.

After the core investigations work, validate opt-in error-rate and tail-latency alerts, including missing-data behavior, before advertising alerting support.

## Container Live Migration

Add a read-only migration dashboard under workload operations. Use the Cast AI reporting API for cluster status and counts over time, a workload breakdown, and migration details with state transitions. Default namespace, kind, workload, and status to All. Preserve the cluster and time range when opening migration details or navigating from workload views.

Verify the empty state and a populated cluster against the Cast AI console before release. The preview cluster returned zero migration events for the checked 30-day range.

## Execution status

- Realized Savings is renamed with its dashboard UID preserved. Grafana matched the reporting API for a closed and a partial period at organization and cluster scope. Manual Cast AI console parity and a supported workload realized savings source still need verification.
- Workload Optimization ranks attributed spend changes for the selected cluster. The live check reconciled 66 workloads. Organization-wide ranking remains open. The spend tables now link to historical cost by cluster, namespace, kind, and workload name. The live API check verified the historical query without a WOOP ID.
- The local Grafana restart reproduced credential loss. Development provisioning now sources the key from the environment. The provisioned data source passed its live health check after restart.
- The WOOP workload events table was verified with both populated and empty live results. Timeline markers, workload-level reliability, the remaining setup work, Grafana Cloud validation, and catalog release remain open.

## Metrics coverage audit

- The main organization returned 19 daily buckets from the Live Migration summary API. Add attempt, success, failure, and disruption trends, cold and warm start duration, startup time saved, eligibility, and failure categories. The cluster summary is scoped by cluster and time. Keep any narrower workload filters scoped to the event and workload views.
- The workload value realization endpoint returned estimated CPU, memory, and total savings, savings share, and resource usage fields in the documented contract. Label these figures as estimated workload optimization impact.
- Add network and data-transfer costs and GPU utilization and waste after validating representative data. Current GPU cost columns cover attributed spend.
- Confirm a supported workload-level reliability API before adding workload request rates, error rates, or latency. The reporting reference exposes cluster-level reliability.

## Radar parity implementation

- Organization Cost now shows purchasing lifecycle, provisioned resources, GPU cost, previous-period change when available, and daily spend for top clusters. Resource Efficiency includes cluster overprovisioning.
- Network Cost shows cluster ingress and egress charges and egress volume by traffic category. Estimated Workload Savings shows the top 100 workloads for the selected scope using the value realization API.
- Live Migration now shows cluster totals, daily outcomes, eligibility, startup duration, and startup time saved above workload and event drill-down.
- Inventory includes Nodes, WOOP Workloads, and Allocation Group definitions. Optimization Constraints, Rebalancing, and Cast AI Event Logs have dedicated read-only dashboards.
- Persistent Volumes returned inventory through Cast AI MCP. The direct API contract for the Grafana data source remains unverified. Also open are GPU utilization and waste, allocation-group trend and efficiency reports, budget reporting, node-template metrics, and application logs.
