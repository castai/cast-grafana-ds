import { test, expect } from '@grafana/plugin-e2e';

test('offers all report types grouped by purpose', async ({ panelEditPage, readProvisionedDataSource }) => {
  const ds = await readProvisionedDataSource({ fileName: 'datasources.yml' });
  await panelEditPage.datasource.set(ds.name);
  const report = panelEditPage.getQueryEditorRow('A').getByLabel('Report', { exact: true });
  await expect(report).toBeVisible();
  await expect(report.locator('option')).toHaveText([
    'Daily compute cost',
    'Organization cost summary',
    'Organization cost change',
    'Cost by cluster',
    'Workload spend change',
    'Attributed cost by workload',
    'Selected workload spend',
    'Selected workload cost rate',
    'Historical workload spend',
    'Historical workload cost rate',
    'Savings summary',
    'Daily savings',
    'Cost by allocation group',
    'CPU efficiency',
    'Memory efficiency',
    'Reliability by cluster',
    'Cluster reliability over time',
    'Reliability by workload',
    'Reliability by namespace',
    'Workload reliability over time',
    'Cast AI clusters',
    'WOOP workloads',
    'WOOP container recommendations',
    'WOOP CPU over time',
    'WOOP memory over time',
    'WOOP workload events',
    'Top cluster cost',
    'Cluster overprovisioning',
    'Network egress cost',
    'Network ingress cost',
    'Network egress volume',
    'Estimated workload savings',
    'Live Migration outcomes',
    'Daily Live Migration outcomes',
    'Live Migration events',
    'Migrations by workload',
    'Live Migration timeline',
    'Node inventory',
    'Node storage inventory',
    'Storage details',
    'Idle cloud disks',
    'Allocation group definitions',
    'Optimization constraints',
    'Rebalancing plans',
    'Cast AI event logs',
  ]);
});

test('edits a historical workload report with its scope', async ({ panelEditPage, readProvisionedDataSource }) => {
  const ds = await readProvisionedDataSource({ fileName: 'datasources.yml' });
  await panelEditPage.datasource.set(ds.name);
  const editor = panelEditPage.getQueryEditorRow('A');
  await editor.getByLabel('Report', { exact: true }).selectOption('historicalWorkloadTrend');
  await expect(editor.getByLabel(/^Cluster ID/)).toBeVisible();
  await expect(editor.getByLabel(/^Namespace/)).toBeVisible();
  await expect(editor.getByLabel(/^Workload kind/)).toBeVisible();
  await expect(editor.getByLabel(/^Workload name/)).toBeVisible();
});
