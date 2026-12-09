import React from 'react';
import { render, screen } from '@testing-library/react';
import { DataSourcePluginOptionsEditorProps } from '@grafana/data';
import { CastOptions, CastSecrets } from '../types';
import { ConfigEditor } from './ConfigEditor';

test('region options include Sandbox', () => {
  const options = {
    jsonData: {},
    secureJsonFields: {},
  } as DataSourcePluginOptionsEditorProps<CastOptions, CastSecrets>['options'];

  render(<ConfigEditor options={options} onOptionsChange={jest.fn()} />);

  expect(screen.getByRole('option', { name: 'Sandbox' })).toHaveValue('sandbox');
});
