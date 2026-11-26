# Cast AI Radar for Grafana

Connect Cast AI to Grafana to explore Kubernetes spend, savings, cost allocation, resource efficiency, and reliability across your organization.

## Connect Cast AI

1. Add **Cast AI Radar** under **Connections → Data sources**.
2. Select the region where your Cast AI organization is hosted. Enter an organization-scoped API key with read access to the reports you want to use.
3. Select **Save & test** to check access to the organization cost report.
4. Open the data source's **Dashboards** tab and import the dashboards you want. The **Cast AI dashboards** menu links the imported dashboards and preserves the time range.

| Dashboard | What you can see |
| --- | --- |
| **Organization Cost** | Organization totals, daily compute costs, and per-cluster cost breakdowns |
| **Realized Savings** | Actual and baseline costs, plus savings from node autoscaling, workload autoscaling, and hibernation |
| **Cost Allocation** | Spend by instance lifecycle and workload counts for each Cast AI allocation group |
| **Resource Efficiency** | Daily provisioned, requested, and used CPU and memory |
| **Workload Optimization (WOOP)** | Attributed workload spend and cost trends, cluster workload inventory, policy and recommendation status, estimated requested and recommended cost, and per-container CPU and memory |
| **Reliability** | Per-cluster request rate, error rate and percentage, and P50/P95/P99 response latency |

Select a cluster row in **Organization Cost** or **Reliability** to open **Workload Optimization** with the same time range. Choose a namespace to scope the spend table, WOOP inventory, workload selector, and detail panels. Enter labels such as `app=checkout,team=platform` to require both matches, or leave Labels blank. Cast Radar applies its report labels to the spend table. The WOOP picker and selected-workload panels use current workload labels. Use the workload selector or click a workload in the inventory to view its containers. The inventory and recommendations show current WOOP state. CPU and memory history and attributed costs follow the time picker. Attributed costs come from Cast Radar. WOOP hourly estimates show modeled costs at current and recommended requests.

### Report behavior

- Cost, savings, and efficiency open on the previous 30 complete UTC days. Reliability opens on the last six hours. Each panel follows Grafana's time picker. The query editor offers a list-price switch for panels that should use cloud list prices.
- Savings and Reliability detect the organization from clusters accessible to the key when there is exactly one. If the key cannot list clusters or can see multiple organizations, enter **Organization ID** explicitly. Use the same organization as the key's default scope so all dashboard totals refer to the same fleet.
- Reported autoscaler savings combine node and workload autoscaling. Hibernation savings appear separately.
- Allocation groups can overlap. A workload may contribute to more than one group, so summing the rows can double-count spend.
- Reliability requires the [Cast AI Reliability Metrics collector](https://docs.cast.ai/docs/reliability-metrics) and observed traffic. The most recent samples can take a few minutes to arrive. The cluster selector shows clusters returned by the reliability report for the selected range.
- An empty allocation table can mean the organization has no configured allocation groups or no matching data in the selected period. Resource Efficiency is an organization-level view.

## Develop locally

Run `npm ci` and `npm run build`. Build the backend with `go run github.com/magefile/mage -v build:linuxARM64` (or `build:linuxAMD64` on amd64). Set `CASTAI_GRAFANA_API_KEY` in the environment before running `npm run server` to provision a credential that survives container restarts. Open Grafana at http://localhost:3000. For UI-managed credentials, add a separate data source through Grafana.

Run `go test ./pkg/...`, `npm run lint`, and `npm run typecheck` to verify the build. With Grafana running, run `npm run e2e` for the editor smoke tests.

See [GA readiness](GA-READINESS.md) for the proposed release phases.
