import { LegacyMetricFindQueryOptions } from '@grafana/data';
import { getBackendSrv, getTemplateSrv } from '@grafana/runtime';
import { DataSource } from './datasource';
import { isReportQueryValid, queryWithReport, resolveUUID } from './queryScope';
import { reportDefinitions, reportGroups } from './reportDefinitions';
import { CastQuery, Report } from './types';

jest.mock('@grafana/runtime', () => ({
  ...jest.requireActual('@grafana/runtime'),
  getBackendSrv: jest.fn(),
  getTemplateSrv: jest.fn(),
}));

const clusterA = '11111111-1111-1111-1111-111111111111';
const clusterB = '22222222-2222-2222-2222-222222222222';
const templateReplace = jest.fn();
const backendPost = jest.fn();

function mockTemplate(values: Record<string, string | string[]> = {}) {
  templateReplace.mockImplementation((value: string, _scopedVars: unknown, format: unknown) => {
    const replacement = values[value] ?? value;
    return typeof format === 'function' ? format(replacement) : replacement;
  });
}

function query(queryType: Report, values: Partial<CastQuery> = {}): CastQuery {
  return { refId: 'A', queryType, ...values };
}

beforeEach(() => {
  jest.clearAllMocks();
  mockTemplate();
  (getTemplateSrv as jest.Mock).mockReturnValue({ replace: templateReplace });
  (getBackendSrv as jest.Mock).mockReturnValue({ post: backendPost });
});

test('all 45 report types have ordered UI definitions', () => {
  const reports = Object.entries(reportDefinitions);
  expect(reports).toHaveLength(45);
  for (const [, definition] of reports) {
    expect(reportGroups).toContain(definition.group);
    expect(definition.label).not.toBe('');
    for (const field of definition.requiredFields ?? []) {
      expect(definition.fields).toContain(field);
    }
  }
});

const newlyClusterScopedReports: Report[] = [
  'networkEgressCost',
  'networkIngressCost',
  'networkEgressBytes',
  'estimatedWorkloadSavings',
  'migrationTotals',
  'migrationDaily',
  'inventoryNodes',
  'nodeStorage',
  'optimizationConstraints',
  'rebalancingPlans',
];

test.each(newlyClusterScopedReports)('%s requires one cluster UUID', (queryType) => {
  expect(DataSource.prototype.filterQuery(query(queryType))).toBe(false);
  expect(DataSource.prototype.filterQuery(query(queryType, { clusterId: '  ' }))).toBe(false);
  expect(DataSource.prototype.filterQuery(query(queryType, { clusterId: clusterA }))).toBe(true);
});

test.each(['allocationCost', 'savingsSummary', 'dailySavings', 'inventoryAllocationGroups', 'auditEvents'] as Report[])('%s allows an absent cluster but rejects an invalid one', (queryType) => {
  expect(isReportQueryValid(query(queryType))).toBe(true);
  expect(isReportQueryValid(query(queryType, { clusterId: 'cluster-a,cluster-b' }))).toBe(false);
  expect(isReportQueryValid(query(queryType, { clusterId: clusterA }))).toBe(true);
});

test.each(['savingsSummary', 'dailySavings'] as Report[])('%s exposes optional cluster filtering', (queryType) => {
  expect(reportDefinitions[queryType]).toMatchObject({ fields: ['clusterId'], cluster: 'optional' });
});

test.each(['allocationCost', 'savingsSummary', 'dailySavings', 'inventoryAllocationGroups', 'auditEvents'] as Report[])('%s rejects multi cluster values', (queryType) => {
  mockTemplate({ $cluster: [clusterA, clusterB] });
  expect(isReportQueryValid(query(queryType, { clusterId: '$cluster' }))).toBe(false);
});

test.each(['', '$cluster', '$__all', '*', 'None', 'cluster-a,cluster-b'])('invalid scoped cluster %p is rejected', (clusterId) => {
  expect(isReportQueryValid(query('workloadList', { clusterId }))).toBe(false);
});

test('single-value and multi-value interpolation are distinguished', () => {
  mockTemplate({ $cluster: [clusterA, clusterB] });
  expect(resolveUUID('$cluster')).toBeUndefined();
  expect(DataSource.prototype.filterQuery(query('workloadList', { clusterId: '$cluster' }))).toBe(false);
  mockTemplate({ $cluster: [clusterA] });
  expect(resolveUUID('$cluster')).toBe(clusterA);
  expect(DataSource.prototype.filterQuery(query('workloadList', { clusterId: '$cluster' }))).toBe(true);
});

test('resolver forwards scoped variables', () => {
  const scopedVars = { cluster: { current: { value: clusterA } } } as never;
  mockTemplate({ $cluster: clusterA });
  expect(resolveUUID('$cluster', scopedVars)).toBe(clusterA);
  expect(templateReplace).toHaveBeenCalledWith('$cluster', scopedVars, expect.any(Function));
});

test('historical workload requires cluster, namespace, kind, and name', () => {
  const historical = query('historicalWorkloadTrend', {
    clusterId: clusterA,
    namespace: 'apps',
    workloadKind: 'Deployment',
    workloadName: 'web',
  });
  expect(isReportQueryValid(historical)).toBe(true);
  for (const field of ['clusterId', 'namespace', 'workloadKind', 'workloadName'] as const) {
    expect(isReportQueryValid({ ...historical, [field]: '' })).toBe(false);
  }
});

test('storage detail distinguishes node and idle disk scope', () => {
  const disk = query('storageDetail', { workloadKind: 'disk', workloadName: 'disk-1', namespace: 'eu-west-1', labelSelector: 'eu-west-1a' });
  const node = query('storageDetail', { workloadKind: 'node', workloadName: 'node-1', clusterId: clusterA });
  expect(isReportQueryValid(disk)).toBe(true);
  expect(isReportQueryValid(node)).toBe(true);
  expect(isReportQueryValid({ ...node, clusterId: '' })).toBe(false);
  expect(isReportQueryValid({ ...disk, workloadKind: 'pod' })).toBe(false);
});

test('variable queries do not POST invalid multi cluster values', async () => {
  mockTemplate({ $cluster: [clusterA, clusterB] });
  const ds = Object.create(DataSource.prototype) as DataSource;
  const options = {
    range: { from: { valueOf: () => 0 }, to: { valueOf: () => 1 } },
    scopedVars: {},
  } as unknown as LegacyMetricFindQueryOptions;
  await expect(ds.metricFindQuery('workloads:$cluster:::', options)).resolves.toEqual([]);
  expect(backendPost).not.toHaveBeenCalled();
});

test('changing report removes fields not used by the new type', () => {
  const next = queryWithReport(
    {
      refId: 'A',
      hide: true,
      queryType: 'historicalWorkloadTrend',
      clusterId: clusterA,
      namespace: 'apps',
      workloadKind: 'Deployment',
      workloadName: 'web',
      useListingPrices: true,
    },
    'dailyCost'
  );
  expect(next).toEqual({ refId: 'A', hide: true, queryType: 'dailyCost', useListingPrices: true });
});
