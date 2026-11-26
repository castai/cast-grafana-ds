import { LegacyMetricFindQueryOptions, ScopedVars } from '@grafana/data';
import { DataSourceWithBackend, getBackendSrv, getTemplateSrv } from '@grafana/runtime';
import { CastOptions, CastQuery } from './types';

interface ClusterVariableResponse {
  results: Record<string, { error?: string; frames?: Array<{ data: { values: string[][] } }> }>;
}

function namespaceFilter(value?: string) {
  return value === '*' || value === '$__all' ? undefined : value;
}

export function isWorkloadDetail(report?: CastQuery['queryType']): boolean {
  return (
    report === 'workloadRecommendations' ||
    report === 'workloadEvents' ||
    report === 'workloadCPU' ||
    report === 'workloadMemory' ||
    report === 'workloadCostSummary' ||
    report === 'workloadCostTrend'
  );
}

export class DataSource extends DataSourceWithBackend<CastQuery, CastOptions> {
  getDefaultQuery(): Partial<CastQuery> {
    return { queryType: 'dailyCost' };
  }

  filterQuery(query: CastQuery): boolean {
    const historical =
      query.queryType === 'historicalWorkloadTotal' ||
      query.queryType === 'historicalWorkloadTrend' ||
      query.queryType === 'workloadReliabilityTrend';
    if (historical) {
      const template = getTemplateSrv();
      return [query.clusterId, query.namespace, query.workloadKind, query.workloadName].every((part) => {
        const value = template.replace(part);
        return Boolean(value && value !== 'None' && value !== '*' && !value.startsWith('$'));
      });
    }
    if (query.queryType === 'storageDetail') {
      const name = getTemplateSrv().replace(query.workloadName);
      return Boolean(name && !name.startsWith('$'));
    }
    if (query.queryType === 'workloadReliability' || query.queryType === 'namespaceReliability') {
      return Boolean(query.clusterId);
    }
    if (query.queryType === 'migrationTimeline') {
      const template = getTemplateSrv();
      const id = namespaceFilter(template.replace(query.migrationId));
      return Boolean(template.replace(query.clusterId) && id && !id.startsWith('$'));
    }
    if (query.queryType === 'migrationEvents' || query.queryType === 'migrationWorkloads') {
      return Boolean(query.clusterId);
    }
    const detail = isWorkloadDetail(query.queryType);
    const needsCluster =
      detail ||
      query.queryType === 'workloadList' ||
      query.queryType === 'workloadCostList' ||
      query.queryType === 'workloadSpendChange' ||
      query.queryType === 'clusterReliability';
    return (
      Boolean(query.queryType) &&
      (!needsCluster || Boolean(query.clusterId?.trim())) &&
      (!detail || Boolean(query.workloadId?.trim()))
    );
  }

  applyTemplateVariables(query: CastQuery, scopedVars: ScopedVars): CastQuery {
    return {
      ...query,
      clusterId: namespaceFilter(getTemplateSrv().replace(query.clusterId, scopedVars)),
      migrationId: namespaceFilter(getTemplateSrv().replace(query.migrationId, scopedVars)),
      migrationStatus: namespaceFilter(getTemplateSrv().replace(query.migrationStatus, scopedVars)),
      workloadKind: namespaceFilter(getTemplateSrv().replace(query.workloadKind, scopedVars)),
      workloadName: namespaceFilter(getTemplateSrv().replace(query.workloadName, scopedVars)),
      workloadId: getTemplateSrv().replace(query.workloadId, scopedVars),
      namespace: namespaceFilter(getTemplateSrv().replace(query.namespace, scopedVars)),
      labelSelector: getTemplateSrv().replace(query.labelSelector, scopedVars),
    };
  }

  async metricFindQuery(query: string, options?: LegacyMetricFindQueryOptions) {
    if (!options?.range) {
      return [];
    }
    const [kind, cluster, namespace, labels, workload] = query.split(':');
    const template = getTemplateSrv();
    const clusterId = template.replace(cluster, options.scopedVars);
    const labelSelector = template.replace(labels, options.scopedVars);
    const selectedNamespace = namespaceFilter(template.replace(namespace, options.scopedVars));
    const migrationColumn = [
      'migrationNamespaces',
      'migrationKinds',
      'migrationWorkloads',
      'migrationStatuses',
    ].indexOf(kind);
    const migration = migrationColumn >= 0;
    const reliabilityColumn = ['reliableNamespaces', 'reliableKinds', 'reliableWorkloads'].indexOf(kind);
    const workloadReliability = reliabilityColumn >= 0;
    const costNamespaces = kind === 'costNamespaces';
    const historical = kind === 'historicalWorkloads' || kind === 'historicalNamespaces';
    const workloadKind = historical ? namespaceFilter(labelSelector) : undefined;
    const workloadVariable =
      costNamespaces || workloadReliability || migration || historical || kind === 'workloads' || kind === 'namespaces';
    if (workloadVariable && !clusterId) {
      return [];
    }
    const queryTypes = costNamespaces
      ? ['costNamespaces']
      : workloadReliability
        ? ['workloadReliability']
        : migration
          ? ['migrationEvents']
          : historical
            ? ['workloadCostList']
            : kind === 'namespaces'
              ? ['workloadList', 'workloadCostList']
              : kind === 'workloads'
                ? ['workloadList']
                : kind === 'reliabilityClusters'
                  ? ['reliabilityFleet']
                  : kind === 'workloadClusters'
                    ? ['workloadClusters']
                    : [];
    if (!queryTypes.length) {
      return [];
    }

    const { from, to } = options.range;
    const { results } = await getBackendSrv().post<ClusterVariableResponse>('/api/ds/query', {
      from: String(from.valueOf()),
      to: String(to.valueOf()),
      queries: queryTypes.map((queryType, index) => ({
        refId: String(index),
        queryType,
        clusterId,
        namespace: selectedNamespace,
        labelSelector: historical || migration || workloadReliability ? undefined : labelSelector,
        workloadKind: migration || workloadReliability ? namespaceFilter(labelSelector) : undefined,
        workloadName: migration ? namespaceFilter(template.replace(workload, options.scopedVars)) : undefined,
        datasource: { type: this.type, uid: this.uid },
      })),
    });
    const result = results['0'];
    if (kind === 'namespaces') {
      const cost = results['1'];
      if (result?.error && cost?.error) {
        throw new Error(result.error);
      }
      const names = new Set([
        ...(result?.frames?.[0]?.data.values[2] ?? []),
        ...(cost?.frames?.[0]?.data.values[1] ?? []),
      ]);
      return [...names]
        .filter(Boolean)
        .sort()
        .map((value) => ({ text: value, value }));
    }
    if (result?.error) {
      throw new Error(result.error);
    }
    if (costNamespaces) {
      const values = result?.frames?.[0]?.data.values[0] ?? [];
      return [...new Set(values.filter(Boolean))].sort().map((value) => ({ text: value, value }));
    }
    if (workloadReliability) {
      const values = result?.frames?.[0]?.data.values[reliabilityColumn] ?? [];
      return [...new Set(values.filter(Boolean))].sort().map((value) => ({ text: value, value }));
    }
    if (migration) {
      const values = result?.frames?.[0]?.data.values[migrationColumn + 1] ?? [];
      return [...new Set(values.filter(Boolean))].sort().map((value) => ({
        text: migrationColumn === 3 ? value.replace(/^CONTAINER_LIVE_MIGRATION_STATUS_/, '') : value,
        value,
      }));
    }
    if (historical) {
      const [names = [], namespaces = [], kinds = []] = result?.frames?.[0]?.data.values ?? [];
      const values =
        kind === 'historicalNamespaces'
          ? namespaces
          : names.filter(
              (_, index) =>
                !workloadKind || workloadKind === '*' || kinds[index]?.toLowerCase() === workloadKind.toLowerCase()
            );
      return [...new Set(values.filter(Boolean))]
        .sort((a, b) => a.localeCompare(b))
        .map((value) => ({ text: value, value }));
    }
    const [names = [], ids = [], namespaces = [], kinds = []] = result?.frames?.[0]?.data.values ?? [];
    return ids
      .map((value, index) => ({
        text: kind === 'workloads' ? `${namespaces[index]}/${names[index]} (${kinds[index]})` : names[index] || value,
        value,
      }))
      .sort((a, b) => a.text.localeCompare(b.text));
  }
}
