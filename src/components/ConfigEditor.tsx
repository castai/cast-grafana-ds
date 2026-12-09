import React, { useId } from 'react';
import { DataSourcePluginOptionsEditorProps } from '@grafana/data';
import { InlineField, Input, SecretInput } from '@grafana/ui';
import { CastOptions, CastSecrets, Region } from '../types';

export function ConfigEditor({
  options,
  onOptionsChange,
}: DataSourcePluginOptionsEditorProps<CastOptions, CastSecrets>) {
  const regionId = useId();
  const keyId = useId();
  const orgId = useId();

  return (
    <>
      <InlineField label="Region" labelWidth={16} htmlFor={regionId}>
        <select
          id={regionId}
          className="gf-form-input"
          value={options.jsonData.region ?? 'us'}
          onChange={({ target }) =>
            onOptionsChange({ ...options, jsonData: { ...options.jsonData, region: target.value as Region } })
          }
        >
          <option value="us">US</option>
          <option value="eu">EU</option>
          <option value="india">India</option>
          <option value="sandbox">Sandbox</option>
        </select>
      </InlineField>
      <InlineField
        label="API key"
        labelWidth={16}
        htmlFor={keyId}
        tooltip="Use a Cast AI API key with read access to the organization's cost reports."
      >
        <SecretInput
          id={keyId}
          width={40}
          isConfigured={options.secureJsonFields.apiKey}
          value={options.secureJsonData?.apiKey ?? ''}
          onChange={({ target }) => onOptionsChange({ ...options, secureJsonData: { apiKey: target.value } })}
          onReset={() =>
            onOptionsChange({
              ...options,
              secureJsonFields: { ...options.secureJsonFields, apiKey: false },
              secureJsonData: { apiKey: '' },
            })
          }
        />
      </InlineField>
      <InlineField
        label="Organization ID"
        labelWidth={16}
        htmlFor={orgId}
        tooltip="Savings and reliability use the organization associated with your clusters. Set the ID if detection is unavailable or ambiguous. Use the organization your API key is scoped to."
      >
        <Input
          id={orgId}
          width={40}
          placeholder="Auto-detect organization ID"
          value={options.jsonData.organizationId ?? ''}
          onChange={({ target }) =>
            onOptionsChange({ ...options, jsonData: { ...options.jsonData, organizationId: target.value } })
          }
        />
      </InlineField>
    </>
  );
}
