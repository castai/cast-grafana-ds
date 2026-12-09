# Cast AI Radar

Explore Cast AI Kubernetes costs, savings, resource efficiency and service reliability in Grafana.

Track organization and cluster spend, identify overprovisioned clusters, and move from cost trends into workload-level context. Start with ready-made dashboards instead of building queries from scratch.

## What you can explore

- **Costs across your organization and clusters:** compute and storage costs, CPU and memory breakdowns, daily trends, and top clusters by spend.
- **Allocation and resource efficiency:** cost allocation, CPU and memory overprovisioning, and workload optimization.
- **Realized savings:** actual cost versus baseline, the reported autoscaler total, and individual source series. Hibernation is separate; use the autoscaler total independently of source trends.
- **Reliability:** request and error throughput, error percentages, and response latency for clusters with Cast AI Reliability Metrics and observed traffic.
- **Workload context:** estimated workload savings, historical workload cost, and drill-downs from Organization Cost cluster rows into Workload Optimization.
- **Other operational views:** network cost and egress volume, nodes and storage, live migrations, and rebalancing.

## Configure the data source

1. Add **Cast AI Radar**, choose a Cast AI region, and enter an organization-scoped **read-only API key**.
2. Select **Save & test**.
3. In **Dashboards**, import the views you need. Start with **Organization Cost**, **Realized Savings**, or **Resource Efficiency**.

For Realized Savings and Reliability, set **Organization ID** if automatic detection fails or finds multiple organizations. Cost, savings, efficiency, and reliability follow the Grafana time range; other views can show current or recent state.

## Requirements and interpretation

- Grafana **13.2.0 or newer**.
- Reliability requires the **Cast AI Reliability Metrics collector** and observed traffic.
- Allocation groups can overlap, so summing their rows can double-count spend.

[Organization and cluster cost reporting](https://docs.cast.ai/docs/organizational-cluster-cost-report)
[Reliability Metrics](https://docs.cast.ai/docs/reliability-metrics)
