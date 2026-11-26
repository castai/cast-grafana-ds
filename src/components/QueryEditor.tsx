import React, { useId } from 'react';
import { QueryEditorProps } from '@grafana/data';
import { InlineField, InlineSwitch, Input } from '@grafana/ui';
import { DataSource, isWorkloadDetail } from '../datasource';
import { CastOptions, CastQuery, Report } from '../types';

export function QueryEditor({ query, onChange, onRunQuery }: QueryEditorProps<DataSource, CastQuery, CastOptions>) {
  const reportId = useId();
  const pricesId = useId();
  const clusterId = useId();
  const workloadId = useId();
  const namespaceId = useId();
  const labelsId = useId();
  const detail = isWorkloadDetail(query.queryType);
  const workload =
    detail ||
    query.queryType === 'workloadList' ||
    query.queryType === 'workloadCostList' ||
    query.queryType === 'workloadSpendChange';
  const attributedCost =
    query.queryType === 'workloadSpendChange' ||
    query.queryType === 'workloadCostList' ||
    query.queryType === 'workloadCostSummary' ||
    query.queryType === 'workloadCostTrend';
  const clusterReports: Report[] = [
    'networkEgressCost',
    'networkIngressCost',
    'networkEgressBytes',
    'estimatedWorkloadSavings',
    'migrationTotals',
    'migrationDaily',
    'inventoryNodes',
    'nodeStorage',
    'inventoryAllocationGroups',
    'optimizationConstraints',
    'rebalancingPlans',
    'auditEvents',
  ];
  const requiresClusterControl = clusterReports.includes(query.queryType);
  const scopedReport =
    query.queryType === 'estimatedWorkloadSavings' ||
    query.queryType === 'optimizationConstraints' ||
    query.queryType === 'auditEvents';
  const pricesSupported = query.queryType === 'estimatedWorkloadSavings' || !requiresClusterControl;
  const reliability = query.queryType === 'reliabilityFleet' || query.queryType === 'clusterReliability';

  function update(changes: Partial<CastQuery>) {
    onChange({ ...query, queryType: query.queryType ?? 'dailyCost', ...changes });
    onRunQuery();
  }

  return (
    <>
      <InlineField label="Report" htmlFor={reportId}>
        <select
          id={reportId}
          className="gf-form-input"
          value={query.queryType ?? 'dailyCost'}
          onChange={({ target }) => update({ queryType: target.value as Report })}
        >
          <optgroup label="Compute cost">
            <option value="dailyCost">Daily compute cost</option>
            <option value="costSummary">Organization cost summary</option>
            <option value="clusterCost">Cost by cluster</option>
            <option value="workloadSpendChange">Workload spend change</option>
            <option value="workloadCostList">Attributed cost by workload</option>
            <option value="workloadCostSummary">Selected workload spend</option>
            <option value="workloadCostTrend">Selected workload cost rate</option>
          </optgroup>
          <optgroup label="Savings">
            <option value="savingsSummary">Savings summary</option>
            <option value="dailySavings">Daily savings</option>
          </optgroup>
          <optgroup label="Allocation">
            <option value="allocationCost">Cost by allocation group</option>
          </optgroup>
          <optgroup label="Efficiency">
            <option value="cpuEfficiency">CPU efficiency</option>
            <option value="memoryEfficiency">Memory efficiency</option>
          </optgroup>
          <optgroup label="Reliability">
            <option value="reliabilityFleet">Reliability by cluster</option>
            <option value="clusterReliability">Cluster reliability over time</option>
          </optgroup>
          <optgroup label="Workload optimization">
            <option value="workloadList">WOOP workloads</option>
            <option value="workloadRecommendations">WOOP container recommendations</option>
            <option value="workloadCPU">WOOP CPU over time</option>
            <option value="workloadEvents">WOOP workload events</option>
            <option value="workloadMemory">WOOP memory over time</option>
          </optgroup>
          <optgroup label="Radar reports">
            <option value="topClusterCost">Top cluster cost</option>
            <option value="clusterEfficiency">Cluster overprovisioning</option>
            <option value="networkEgressCost">Network egress cost</option>
            <option value="networkIngressCost">Network ingress cost</option>
            <option value="networkEgressBytes">Network egress volume</option>
            <option value="estimatedWorkloadSavings">Estimated workload savings</option>
            <option value="migrationTotals">Live Migration outcomes</option>
            <option value="migrationDaily">Daily Live Migration outcomes</option>
            <option value="inventoryNodes">Node inventory</option>
            <option value="nodeStorage">Node storage inventory</option>
            <option value="idleDisks">Idle cloud disks</option>
            <option value="inventoryAllocationGroups">Allocation group definitions</option>
            <option value="optimizationConstraints">Optimization constraints</option>
            <option value="rebalancingPlans">Rebalancing plans</option>
            <option value="auditEvents">Cast AI event logs</option>
          </optgroup>
        </select>
      </InlineField>
      {(query.queryType === 'clusterReliability' || workload || requiresClusterControl) && (
        <InlineField
          label="Cluster ID"
          htmlFor={clusterId}
          tooltip="Use a Cast AI cluster UUID or a single-value dashboard variable."
        >
          <Input
            id={clusterId}
            width={42}
            value={query.clusterId ?? ''}
            onChange={({ target }) => onChange({ ...query, clusterId: target.value.trim() })}
            onBlur={onRunQuery}
          />
        </InlineField>
      )}
      {(workload || scopedReport) && (
        <InlineField label={query.queryType === 'auditEvents' ? 'Search events' : 'Namespace'} htmlFor={namespaceId}>
          <Input
            id={namespaceId}
            width={30}
            value={query.namespace ?? ''}
            placeholder="All namespaces"
            onChange={({ target }) => onChange({ ...query, namespace: target.value.trim() })}
            onBlur={onRunQuery}
          />
        </InlineField>
      )}
      {workload && (
        <InlineField
          label="Label selector"
          htmlFor={labelsId}
          tooltip="Comma-separated key=value requirements. All must match."
        >
          <Input
            id={labelsId}
            width={36}
            value={query.labelSelector ?? ''}
            placeholder="app=checkout,team=platform"
            onChange={({ target }) => onChange({ ...query, labelSelector: target.value })}
            onBlur={onRunQuery}
          />
        </InlineField>
      )}
      {detail && (
        <InlineField label="Workload ID" htmlFor={workloadId}>
          <Input
            id={workloadId}
            width={42}
            value={query.workloadId ?? ''}
            onChange={({ target }) => onChange({ ...query, workloadId: target.value.trim() })}
            onBlur={onRunQuery}
          />
        </InlineField>
      )}
      {!reliability && pricesSupported && (!workload || attributedCost) && (
        <InlineField
          label="Use list prices"
          htmlFor={pricesId}
          tooltip="Use cloud list prices instead of configured Cast AI price adjustments."
        >
          <InlineSwitch
            id={pricesId}
            value={query.useListingPrices ?? false}
            onChange={() => update({ useListingPrices: !query.useListingPrices })}
          />
        </InlineField>
      )}
    </>
  );
}
