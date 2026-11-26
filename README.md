# Cast AI Radar for Grafana

Cast AI Radar brings Kubernetes cost, savings, efficiency, reliability, and operational reports into Grafana. The plugin queries Cast AI directly using the configured organization's API key. It includes dashboards and a query editor for building additional panels.

**Status:** Internal pilot. The repository builds an unsigned development plugin. Catalog publication and Grafana Cloud validation are tracked in the [release plan](PLAN.md).

## Run the pilot locally

You need Node.js 24.5 or newer, Go 1.27.3 or newer, Docker with Compose, and a Cast AI API key with read access to the reports you want to use.

1. Clone the repository and install and build the frontend.

   ```sh
   git clone git@github.com:castai/cast-grafana-ds.git
   cd cast-grafana-ds
   npm ci
   npm run build
   ```

2. Build the Linux backend for the architecture that runs your Grafana container.

   ```sh
   # ARM64, including Docker on Apple Silicon
   CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o dist/gpx_radar_linux_arm64 ./pkg

   # AMD64
   CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o dist/gpx_radar_linux_amd64 ./pkg
   ```

3. Start Grafana with `npm run server` and open [localhost:3000](http://localhost:3000). Add **Cast AI Radar** under **Connections → Data sources**. Select your region, enter your API key, then select **Save & test**. For organization reporting, set **Organization ID** if the key can see more than one organization or automatic detection is unavailable.

4. Open the data source’s **Dashboards** tab and import the dashboards you want. Start with **Organization Cost**. Import related detail dashboards as well so the drill-down links resolve. The **Cast AI dashboards** menu lists imported views.

For automated local setup, set `CASTAI_GRAFANA_API_KEY` in the environment before starting Compose. The preconfigured development data source uses that value on restart and defaults to the US region. UI-managed keys belong in a separate data source created in Grafana. Grafana keeps entered keys in secure data-source settings.

## What to try

| Workflow | Dashboards |
| --- | --- |
| Explain a spend change | **Organization Cost** → **Workload Optimization** → **Historical Workload Cost**. Compare periods, locate the workload driving the change, and inspect its historical attributed spend. |
| Understand savings | **Realized Savings** for actual and projected baseline costs and reported savings. **Estimated Workload Savings** ranks workload optimization estimates within a cluster and namespace. |
| Investigate service health | **Reliability** → **Workload Reliability**. Select a cluster, narrow to a namespace, and select a workload to see throughput, errors, and tail latency. |
| Inspect a migration | **Live Migration** shows cluster outcomes, workload counts, and events. Select a migration ID to open its timeline. |
| Explore cost and capacity | **Cost Allocation**, **Allocation Groups**, **Resource Efficiency**, **Network Cost**, **Nodes**, and **Storage Inventory**. Storage rows link to **Storage Details**. |
| Review operations | **Optimization Constraints**, **Rebalancing**, and **Event Logs** show reported restrictions, recent plans, and Cast AI audit events. |

## Read the numbers

- **Total cluster spend** includes storage. The on-demand, Spot, and Spot fallback cards describe compute purchasing categories. For ranges under a day, cost cards still show selected-period totals and cost charts show average rates in USD/hour.
- **Realized Savings** displays the API-reported autoscaler total and separately reported source metrics. Use the source series to compare trends. **Estimated Workload Savings** shows modeled impact and is capped at the top 100 workloads for the selected scope.
- **Allocation groups** can overlap. Summing group rows can double-count spend. Workload cost reports use historical attribution, while WOOP inventory and recommendations reflect current workload state.
- **Reliability** requires the Cast AI Reliability Metrics collector and observed traffic. Namespace request and error rates are aggregated across measured workloads. Latency percentiles are shown at the scope reported by Cast AI. [Cast AI Reliability Metrics](https://docs.cast.ai/docs/reliability-metrics)
- **Inventory and snapshots** reflect the latest available data. Rebalancing shows up to 100 recent plans. Event Logs shows up to 500 matching audit events. Storage Inventory covers node storage and idle disks. Individual Persistent Volumes and application log streams remain open pilot gaps.

## Develop and verify

The Go backend handles authenticated Cast AI requests, pagination, and Grafana data frames. The TypeScript frontend provides data-source configuration, query editing, and dashboard filters. Build output goes to `dist/`, which the local Grafana container mounts as the plugin.

```sh
npm run lint
npm run typecheck
go test ./pkg/...
npm run build
```

With Grafana running, install Chromium once with `npx playwright install chromium`, then run `npm run e2e`. Set `GRAFANA_URL` if the instance runs on a different port.

**Troubleshooting.** If **Save & test** fails, check the region, organization scope, and the key’s read permissions. A successful health check confirms organization cost access. If a specific panel is empty, check its selected cluster, time range, feature coverage, and permissions. For workload and storage detail, use a row link from the corresponding inventory or summary view.
