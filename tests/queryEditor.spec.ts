import { test, expect } from '@grafana/plugin-e2e';

test('offers cost, savings, allocation, efficiency, and reliability reports', async ({
  panelEditPage,
  readProvisionedDataSource,
}) => {
  const ds = await readProvisionedDataSource({ fileName: 'datasources.yml' });
  await panelEditPage.datasource.set(ds.name);
  const report = panelEditPage.getQueryEditorRow('A').getByLabel('Report', { exact: true });
  await expect(report).toBeVisible();
  await expect(report.locator('option')).toHaveText([
    'Daily compute cost',
    'Organization cost summary',
    'Cost by cluster',
    'Workload spend change',
    'Attributed cost by workload',
    'Selected workload spend',
    'Selected workload cost rate',
    'Savings summary',
    'Daily savings',
    'Cost by allocation group',
    'CPU efficiency',
    'Memory efficiency',
    'Reliability by cluster',
    'Cluster reliability over time',
    'WOOP workloads',
    'WOOP container recommendations',
    'WOOP CPU over time',
    'WOOP workload events',
    'WOOP memory over time',
    'Top cluster cost',
    'Cluster overprovisioning',
    'Network egress cost',
    'Network ingress cost',
    'Network egress volume',
    'Estimated workload savings',
    'Live Migration outcomes',
    'Daily Live Migration outcomes',
    'Node inventory',
    'Node storage inventory',
    'Idle cloud disks',
    'Allocation group definitions',
    'Optimization constraints',
    'Rebalancing plans',
    'Cast AI event logs',
  ]);
});
