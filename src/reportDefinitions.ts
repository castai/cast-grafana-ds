import { Report } from './types';

export const queryFields = [
  'clusterId',
  'workloadId',
  'migrationId',
  'migrationStatus',
  'workloadKind',
  'workloadName',
  'namespace',
  'labelSelector',
] as const;

export type QueryField = (typeof queryFields)[number];
export type ScalarField = Exclude<QueryField, 'clusterId' | 'workloadId'>;
export type ReportGroup =
  | 'Compute cost'
  | 'Savings'
  | 'Allocation'
  | 'Efficiency'
  | 'Reliability'
  | 'Workload optimization'
  | 'Radar reports';

export interface ReportDefinition {
  label: string;
  group: ReportGroup;
  fields?: readonly QueryField[];
  requiredFields?: readonly ScalarField[];
  cluster?: 'required' | 'optional' | 'node';
  useListingPrices?: boolean;
  fieldLabels?: Partial<Record<QueryField, string>>;
}

export const reportGroups: readonly ReportGroup[] = [
  'Compute cost',
  'Savings',
  'Allocation',
  'Efficiency',
  'Reliability',
  'Workload optimization',
  'Radar reports',
];

export const reportDefinitions: Record<Report, ReportDefinition> = {
  dailyCost: {
    label: 'Daily compute cost',
    group: 'Compute cost',
    useListingPrices: true,
  },
  costSummary: {
    label: 'Organization cost summary',
    group: 'Compute cost',
    useListingPrices: true,
  },
  costChange: {
    label: 'Organization cost change',
    group: 'Compute cost',
    useListingPrices: true,
  },
  clusterCost: {
    label: 'Cost by cluster',
    group: 'Compute cost',
    useListingPrices: true,
  },
  workloadSpendChange: {
    label: 'Workload spend change',
    group: 'Compute cost',
    fields: ['clusterId', 'namespace', 'workloadKind', 'workloadName', 'labelSelector'],
    cluster: 'required',
    useListingPrices: true,
  },
  workloadCostList: {
    label: 'Attributed cost by workload',
    group: 'Compute cost',
    fields: ['clusterId', 'namespace', 'workloadKind', 'workloadName', 'labelSelector'],
    cluster: 'required',
    useListingPrices: true,
  },
  workloadCostSummary: {
    label: 'Selected workload spend',
    group: 'Compute cost',
    fields: ['clusterId', 'workloadId', 'namespace', 'labelSelector'],
    cluster: 'required',
    useListingPrices: true,
  },
  workloadCostTrend: {
    label: 'Selected workload cost rate',
    group: 'Compute cost',
    fields: ['clusterId', 'workloadId', 'namespace', 'labelSelector'],
    cluster: 'required',
    useListingPrices: true,
  },
  historicalWorkloadTotal: {
    label: 'Historical workload spend',
    group: 'Compute cost',
    fields: ['clusterId', 'namespace', 'workloadKind', 'workloadName'],
    requiredFields: ['namespace', 'workloadKind', 'workloadName'],
    cluster: 'required',
    useListingPrices: true,
  },
  historicalWorkloadTrend: {
    label: 'Historical workload cost rate',
    group: 'Compute cost',
    fields: ['clusterId', 'namespace', 'workloadKind', 'workloadName'],
    requiredFields: ['namespace', 'workloadKind', 'workloadName'],
    cluster: 'required',
    useListingPrices: true,
  },
  savingsSummary: {
    label: 'Savings summary',
    group: 'Savings',
    fields: ['clusterId'],
    cluster: 'optional',
    useListingPrices: true,
  },
  dailySavings: {
    label: 'Daily savings',
    group: 'Savings',
    fields: ['clusterId'],
    cluster: 'optional',
    useListingPrices: true,
  },
  allocationCost: {
    label: 'Cost by allocation group',
    group: 'Allocation',
    fields: ['clusterId'],
    cluster: 'optional',
    useListingPrices: true,
  },
  cpuEfficiency: {
    label: 'CPU efficiency',
    group: 'Efficiency',
    useListingPrices: true,
  },
  memoryEfficiency: {
    label: 'Memory efficiency',
    group: 'Efficiency',
    useListingPrices: true,
  },
  reliabilityFleet: {
    label: 'Reliability by cluster',
    group: 'Reliability',
  },
  clusterReliability: {
    label: 'Cluster reliability over time',
    group: 'Reliability',
    fields: ['clusterId'],
    cluster: 'required',
  },
  workloadReliability: {
    label: 'Reliability by workload',
    group: 'Reliability',
    fields: ['clusterId', 'namespace', 'workloadKind', 'workloadName'],
    cluster: 'required',
  },
  namespaceReliability: {
    label: 'Reliability by namespace',
    group: 'Reliability',
    fields: ['clusterId', 'namespace', 'workloadKind', 'workloadName'],
    cluster: 'required',
  },
  workloadReliabilityTrend: {
    label: 'Workload reliability over time',
    group: 'Reliability',
    fields: ['clusterId', 'namespace', 'workloadKind', 'workloadName'],
    requiredFields: ['namespace', 'workloadKind', 'workloadName'],
    cluster: 'required',
  },
  workloadClusters: {
    label: 'Cast AI clusters',
    group: 'Workload optimization',
  },
  workloadList: {
    label: 'WOOP workloads',
    group: 'Workload optimization',
    fields: ['clusterId', 'namespace', 'labelSelector'],
    cluster: 'required',
  },
  workloadRecommendations: {
    label: 'WOOP container recommendations',
    group: 'Workload optimization',
    fields: ['clusterId', 'workloadId', 'namespace', 'labelSelector'],
    cluster: 'required',
  },
  workloadCPU: {
    label: 'WOOP CPU over time',
    group: 'Workload optimization',
    fields: ['clusterId', 'workloadId', 'namespace', 'labelSelector'],
    cluster: 'required',
  },
  workloadMemory: {
    label: 'WOOP memory over time',
    group: 'Workload optimization',
    fields: ['clusterId', 'workloadId', 'namespace', 'labelSelector'],
    cluster: 'required',
  },
  workloadEvents: {
    label: 'WOOP workload events',
    group: 'Workload optimization',
    fields: ['clusterId', 'workloadId', 'namespace', 'labelSelector'],
    cluster: 'required',
  },
  topClusterCost: {
    label: 'Top cluster cost',
    group: 'Radar reports',
    useListingPrices: true,
  },
  clusterEfficiency: {
    label: 'Cluster overprovisioning',
    group: 'Radar reports',
    useListingPrices: true,
  },
  networkEgressCost: {
    label: 'Network egress cost',
    group: 'Radar reports',
    fields: ['clusterId'],
    cluster: 'required',
  },
  networkIngressCost: {
    label: 'Network ingress cost',
    group: 'Radar reports',
    fields: ['clusterId'],
    cluster: 'required',
  },
  networkEgressBytes: {
    label: 'Network egress volume',
    group: 'Radar reports',
    fields: ['clusterId'],
    cluster: 'required',
  },
  estimatedWorkloadSavings: {
    label: 'Estimated workload savings',
    group: 'Radar reports',
    fields: ['clusterId', 'namespace', 'workloadKind', 'workloadName'],
    cluster: 'required',
    useListingPrices: true,
  },
  migrationTotals: {
    label: 'Live Migration outcomes',
    group: 'Radar reports',
    fields: ['clusterId'],
    cluster: 'required',
  },
  migrationDaily: {
    label: 'Daily Live Migration outcomes',
    group: 'Radar reports',
    fields: ['clusterId'],
    cluster: 'required',
  },
  migrationEvents: {
    label: 'Live Migration events',
    group: 'Radar reports',
    fields: ['clusterId', 'namespace', 'workloadKind', 'workloadName', 'migrationStatus'],
    cluster: 'required',
  },
  migrationWorkloads: {
    label: 'Migrations by workload',
    group: 'Radar reports',
    fields: ['clusterId', 'namespace', 'workloadKind', 'workloadName', 'migrationStatus'],
    cluster: 'required',
  },
  migrationTimeline: {
    label: 'Live Migration timeline',
    group: 'Radar reports',
    fields: ['clusterId', 'migrationId'],
    requiredFields: ['migrationId'],
    cluster: 'required',
  },
  inventoryNodes: {
    label: 'Node inventory',
    group: 'Radar reports',
    fields: ['clusterId'],
    cluster: 'required',
  },
  nodeStorage: {
    label: 'Node storage inventory',
    group: 'Radar reports',
    fields: ['clusterId'],
    cluster: 'required',
  },
  storageDetail: {
    label: 'Storage details',
    group: 'Radar reports',
    fields: ['clusterId', 'workloadKind', 'workloadName', 'namespace', 'labelSelector'],
    requiredFields: ['workloadKind', 'workloadName'],
    cluster: 'node',
    fieldLabels: {
      workloadKind: 'Storage kind',
      workloadName: 'Node or disk name',
      namespace: 'Region',
      labelSelector: 'Zone',
    },
  },
  idleDisks: {
    label: 'Idle cloud disks',
    group: 'Radar reports',
  },
  inventoryAllocationGroups: {
    label: 'Allocation group definitions',
    group: 'Radar reports',
    fields: ['clusterId'],
    cluster: 'optional',
  },
  optimizationConstraints: {
    label: 'Optimization constraints',
    group: 'Radar reports',
    fields: ['clusterId', 'namespace'],
    cluster: 'required',
  },
  rebalancingPlans: {
    label: 'Rebalancing plans',
    group: 'Radar reports',
    fields: ['clusterId'],
    cluster: 'required',
  },
  auditEvents: {
    label: 'Cast AI event logs',
    group: 'Radar reports',
    fields: ['clusterId', 'namespace'],
    cluster: 'optional',
    fieldLabels: {
      namespace: 'Search events',
    },
  },
} satisfies Record<Report, ReportDefinition>;
