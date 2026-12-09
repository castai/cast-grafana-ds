import { DataSourceJsonData } from '@grafana/data';
import { DataQuery } from '@grafana/schema';

export type Report =
  | 'dailyCost'
  | 'costSummary'
  | 'costChange'
  | 'clusterCost'
  | 'allocationCost'
  | 'cpuEfficiency'
  | 'memoryEfficiency'
  | 'savingsSummary'
  | 'dailySavings'
  | 'reliabilityFleet'
  | 'clusterReliability'
  | 'workloadReliability'
  | 'namespaceReliability'
  | 'workloadReliabilityTrend'
  | 'workloadClusters'
  | 'workloadList'
  | 'workloadRecommendations'
  | 'workloadCPU'
  | 'workloadMemory'
  | 'workloadCostList'
  | 'workloadCostSummary'
  | 'workloadCostTrend'
  | 'workloadSpendChange'
  | 'historicalWorkloadTotal'
  | 'historicalWorkloadTrend'
  | 'workloadEvents'
  | 'migrationEvents'
  | 'migrationWorkloads'
  | 'migrationTimeline'
  | 'topClusterCost'
  | 'clusterEfficiency'
  | 'networkEgressCost'
  | 'networkIngressCost'
  | 'networkEgressBytes'
  | 'estimatedWorkloadSavings'
  | 'migrationTotals'
  | 'migrationDaily'
  | 'inventoryNodes'
  | 'nodeStorage'
  | 'storageDetail'
  | 'idleDisks'
  | 'inventoryAllocationGroups'
  | 'optimizationConstraints'
  | 'rebalancingPlans'
  | 'auditEvents';
export type Region = 'us' | 'eu' | 'india' | 'sandbox';

export interface CastQuery extends DataQuery {
  queryType: Report;
  useListingPrices?: boolean;
  clusterId?: string;
  workloadId?: string;
  migrationId?: string;
  migrationStatus?: string;
  workloadKind?: string;
  workloadName?: string;
  namespace?: string;
  labelSelector?: string;
}

export interface CastOptions extends DataSourceJsonData {
  region?: Region;
  organizationId?: string;
}

export interface CastSecrets {
  apiKey?: string;
}
