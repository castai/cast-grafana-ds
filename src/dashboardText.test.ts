import { readFileSync } from 'fs';
import { join } from 'path';

interface DashboardPanel {
  title?: string;
  description?: string;
  targets?: Array<{ queryType?: string }>;
  panels?: DashboardPanel[];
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
