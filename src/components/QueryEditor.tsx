import React, { useId } from 'react';
import { QueryEditorProps } from '@grafana/data';
import { InlineField, InlineSwitch, Input } from '@grafana/ui';
import { DataSource } from '../datasource';
import { isReportFieldRequired, isReportFieldValid, queryWithReport } from '../queryScope';
import { QueryField, reportDefinitions, reportGroups } from '../reportDefinitions';
import { CastOptions, CastQuery, Report } from '../types';

const fieldLabels: Record<QueryField, string> = {
  clusterId: 'Cluster ID',
  workloadId: 'Workload ID',
  migrationId: 'Migration ID',
  migrationStatus: 'Migration status',
  workloadKind: 'Workload kind',
  workloadName: 'Workload name',
  namespace: 'Namespace',
  labelSelector: 'Label selector',
};

function fieldWidth(field: QueryField): number {
  if (field === 'clusterId' || field === 'workloadId') {
    return 42;
  }
  if (field === 'labelSelector') {
    return 36;
  }
  return 30;
}

function fieldError(field: QueryField, label: string): string {
  if (field === 'clusterId') {
    return 'Select a single Cast AI cluster UUID.';
  }
  if (field === 'workloadId') {
    return 'Select a single Cast AI workload UUID.';
  }
  return `Provide a resolved ${label.toLowerCase()}.`;
}

export function QueryEditor({ query, onChange, onRunQuery }: QueryEditorProps<DataSource, CastQuery, CastOptions>) {
  const editorId = useId();
  const definition = reportDefinitions[query.queryType ?? 'dailyCost'];

  function update(changes: Partial<CastQuery>) {
    onChange({ ...query, queryType: query.queryType ?? 'dailyCost', ...changes });
    onRunQuery();
  }

  function changeReport(queryType: Report) {
    onChange(queryWithReport(query, queryType));
    onRunQuery();
  }

  return (
    <>
      <InlineField label="Report" htmlFor={`${editorId}-report`}>
        <select
          id={`${editorId}-report`}
          className="gf-form-input"
          value={query.queryType ?? 'dailyCost'}
          onChange={({ target }) => changeReport(target.value as Report)}
        >
          {reportGroups.map((group) => (
            <optgroup key={group} label={group}>
              {Object.entries(reportDefinitions)
                .filter(([, report]) => report.group === group)
                .map(([queryType, report]) => (
                  <option key={queryType} value={queryType}>
                    {report.label}
                  </option>
                ))}
            </optgroup>
          ))}
        </select>
      </InlineField>
      {(definition.fields ?? []).map((field) => {
        const id = `${editorId}-${field}`;
        const label = definition.fieldLabels?.[field] ?? fieldLabels[field];
        const valid = isReportFieldValid(query, field);
        const required = isReportFieldRequired(query, field);
        return (
          <InlineField
            key={field}
            label={label}
            htmlFor={id}
            required={required}
            invalid={!valid}
            error={valid ? undefined : fieldError(field, label)}
            tooltip={field === 'labelSelector' && query.queryType !== 'storageDetail' ? 'Comma-separated key=value requirements. All must match.' : undefined}
          >
            <Input
              id={id}
              width={fieldWidth(field)}
              value={query[field] ?? ''}
              placeholder={field === 'namespace' && query.queryType !== 'auditEvents' && query.queryType !== 'storageDetail' ? 'All namespaces' : undefined}
              onChange={({ target }) =>
                onChange({ ...query, [field]: field === 'labelSelector' ? target.value : target.value.trim() })
              }
              onBlur={onRunQuery}
            />
          </InlineField>
        );
      })}
      {definition.useListingPrices && (
        <InlineField
          label="Use list prices"
          htmlFor={`${editorId}-prices`}
          tooltip="Use cloud list prices instead of configured Cast AI price adjustments."
        >
          <InlineSwitch
            id={`${editorId}-prices`}
            value={query.useListingPrices ?? false}
            onChange={() => update({ useListingPrices: !query.useListingPrices })}
          />
        </InlineField>
      )}
    </>
  );
}
