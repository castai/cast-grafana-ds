# Cast AI Radar

Explore Cast AI Kubernetes compute costs, savings, cost allocation, resource efficiency, and reliability in Grafana.

![Cast AI Radar Organization Cost dashboard populated with synthetic example data.](img/screenshots/organization-cost.png)

Add a **Cast AI Radar** data source, select your Cast AI region, and enter an organization-scoped read-only API key. Select **Save & test** to check access to the cost report. In the data source's **Dashboards** tab, import **Organization Cost**, **Realized Savings**, **Cost Allocation**, **Resource Efficiency**, **Reliability**, or **Workload Optimization**. Select a cluster row in Organization Cost or Reliability to explore its WOOP workloads.

**Realized Savings** and **Reliability** automatically detect the organization when the key can list clusters from exactly one organization. Set **Organization ID** in the data source configuration if detection is unavailable. Use the organization your API key is scoped to.

All dashboards follow the Grafana time range. Reliability shows throughput, error rates, and response latency for clusters with the [Cast AI Reliability Metrics collector](https://docs.cast.ai/docs/reliability-metrics) and observed traffic. Realized Savings shows the reported autoscaler total and the individual source series. Hibernation is reported separately. Allocation groups can overlap, so summing their rows can double-count spend.
