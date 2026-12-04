import React from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import { DataSource } from '../datasource';
import { QueryEditor } from './QueryEditor';

jest.mock('@grafana/runtime', () => ({
  ...jest.requireActual('@grafana/runtime'),
  getTemplateSrv: () => ({
    replace: (value: string, _scopedVars: unknown, format: unknown) => (typeof format === 'function' ? format(value) : value),
  }),
}));

function renderHistoricalQuery() {
  const onChange = jest.fn();
  const onRunQuery = jest.fn();
  render(
    <QueryEditor
      datasource={Object.create(DataSource.prototype) as DataSource}
      query={{
        refId: 'A',
        queryType: 'historicalWorkloadTrend',
        clusterId: '11111111-1111-1111-1111-111111111111',
        namespace: 'apps',
        workloadKind: 'Deployment',
        workloadName: 'web',
      }}
      onChange={onChange}
      onRunQuery={onRunQuery}
    />
  );
  return { onChange, onRunQuery };
}

test('saved historical query exposes its actual type, all 45 options, and required scope', () => {
  renderHistoricalQuery();
  const report = screen.getByLabelText('Report') as HTMLSelectElement;
  expect(report.options).toHaveLength(45);
  expect(report.value).toBe('historicalWorkloadTrend');
  expect(report.selectedOptions[0].textContent).toBe('Historical workload cost rate');
  expect(screen.getByLabelText(/^Cluster ID/)).toHaveValue('11111111-1111-1111-1111-111111111111');
  expect(screen.getByLabelText(/^Namespace/)).toHaveValue('apps');
  expect(screen.getByLabelText(/^Workload kind/)).toHaveValue('Deployment');
  expect(screen.getByLabelText(/^Workload name/)).toHaveValue('web');
});

test('changing report clears incompatible filters', () => {
  const { onChange, onRunQuery } = renderHistoricalQuery();
  fireEvent.change(screen.getByLabelText('Report'), { target: { value: 'dailyCost' } });
  expect(onChange).toHaveBeenCalledWith({ refId: 'A', queryType: 'dailyCost' });
  expect(onRunQuery).toHaveBeenCalled();
});
