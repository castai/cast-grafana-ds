import { readFileSync } from 'fs';
import { join } from 'path';

interface DashboardPanel {
  title?: string;
  description?: string;
  targets?: Array<{ queryType?: string; clusterId?: string }>;
  panels?: DashboardPanel[];
}

interface Dashboard {
  panels?: DashboardPanel[];
  templating?: {
    list?: Array<{
      name?: string;
      label?: string;
      query?: string;
      multi?: boolean;
      includeAll?: boolean;
      allValue?: string;
      current?: { text?: string; value?: string };
    }>;
  };
}

function panels(file: string): DashboardPanel[] {
  const dashboard = JSON.parse(readFileSync(join(process.cwd(), 'src', 'dashboards', file), 'utf8')) as DashboardPanel;
  const result: DashboardPanel[] = [];
  const visit = (items: DashboardPanel[]) => {
    for (const item of items) {
      result.push(item);
      visit(item.panels ?? []);
    }
  };
  visit(dashboard.panels ?? []);
  return result;
}

test('allocation dashboard connects an all-clusters variable to the report', () => {
  const dashboard = JSON.parse(readFileSync(join(process.cwd(), 'src', 'dashboards', 'allocation.json'), 'utf8')) as Dashboard;
  expect(dashboard.templating?.list?.[0]).toMatchObject({
    name: 'cluster',
    label: 'Cluster',
    query: 'workloadClusters',
    multi: false,
    includeAll: true,
    allValue: '*',
    current: { text: 'All', value: '$__all' },
  });
  expect(dashboard.panels?.[0].targets?.[0]).toMatchObject({ queryType: 'allocationCost', clusterId: '$cluster' });
});

test('allocation groups dashboard connects one all-clusters variable to the report', () => {
  const dashboard = JSON.parse(readFileSync(join(process.cwd(), 'src', 'dashboards', 'inventory.json'), 'utf8')) as Dashboard;
  expect(dashboard.templating?.list).toHaveLength(1);
  expect(dashboard.templating?.list?.[0]).toMatchObject({
    name: 'cluster',
    label: 'Cluster',
    query: 'workloadClusters',
    multi: false,
    includeAll: true,
    allValue: '*',
    current: { text: 'All', value: '$__all' },
  });
  expect(dashboard.panels?.[0].targets?.[0]).toMatchObject({ queryType: 'inventoryAllocationGroups', clusterId: '$cluster' });
});

test('historical workload description does not claim a WOOP inventory source', () => {
  const panel = panels('historical-workload.json').find((item) => item.title === 'Selected workload cost rate');
  expect(panel?.targets?.[0].queryType).toBe('historicalWorkloadTrend');
  expect(panel?.description).toContain('historical');
  expect(panel?.description).not.toContain('WOOP inventory');
});

test('migration savings have descriptions distinct from eligibility snapshots', () => {
  const items = panels('live-migration.json');
  for (const title of ['Startup time saved', 'Qualifying migrations']) {
    const panel = items.find((item) => item.title === title);
    expect(panel?.targets?.[0].queryType).toBe('migrationTotals');
    expect(panel?.description).toContain('qualifying migrations');
    expect(panel?.description).not.toContain('Eligibility reflects');
  }
});
