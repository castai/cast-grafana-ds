import { ScopedVars } from '@grafana/data';
import { getTemplateSrv } from '@grafana/runtime';
import { QueryField, queryFields, reportDefinitions } from './reportDefinitions';
import { CastQuery, Report } from './types';

const uuidPattern = /^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/;

function resolvedValue(value: string | undefined, scopedVars?: ScopedVars): string | null | undefined {
  if (value === undefined) {
    return undefined;
  }
  let multi = false;
  const interpolated = getTemplateSrv()
    .replace(value, scopedVars, (variableValue: string | string[]) => {
      if (!Array.isArray(variableValue)) {
        return variableValue;
      }
      if (variableValue.length !== 1) {
        multi = true;
        return '';
      }
      return variableValue[0];
    })
    .trim();
  if (multi) {
    return null;
  }
  return interpolated;
}

function resolvedScalar(value: string | undefined, scopedVars?: ScopedVars): string | undefined {
  const resolved = resolvedValue(value, scopedVars);
  if (
    !resolved ||
    resolved === 'None' ||
    resolved === '*' ||
    resolved === '$__all' ||
    resolved.startsWith('$') ||
    resolved === '.' ||
    resolved === '..' ||
    /[/\\]/.test(resolved)
  ) {
    return undefined;
  }
  return resolved;
}

export function resolveUUID(value: string | undefined, scopedVars?: ScopedVars): string | undefined {
  const resolved = resolvedValue(value, scopedVars);
  return resolved && uuidPattern.test(resolved) ? resolved : undefined;
}

function validOptionalUUID(value: string | undefined, scopedVars?: ScopedVars): boolean {
  const resolved = resolvedValue(value, scopedVars);
  if (resolved === null) {
    return false;
  }
  return !resolved || resolved === '*' || resolved === '$__all' || uuidPattern.test(resolved);
}

export function isReportFieldRequired(query: CastQuery, field: QueryField, scopedVars?: ScopedVars): boolean {
  const definition = reportDefinitions[query.queryType];
  if (field === 'workloadId') {
    return true;
  }
  if (field === 'clusterId') {
    if (definition.cluster === 'required') {
      return true;
    }
    if (definition.cluster === 'node') {
      return resolvedScalar(query.workloadKind, scopedVars) === 'node';
    }
    return false;
  }
  return definition.requiredFields?.includes(field) ?? false;
}

export function isReportFieldValid(query: CastQuery, field: QueryField, scopedVars?: ScopedVars): boolean {
  const definition = reportDefinitions[query.queryType];
  if (field === 'clusterId') {
    if (definition.cluster === 'required') {
      return resolveUUID(query.clusterId, scopedVars) !== undefined;
    }
    if (definition.cluster === 'optional') {
      return validOptionalUUID(query.clusterId, scopedVars);
    }
    const kind = resolvedScalar(query.workloadKind, scopedVars);
    return kind !== 'node' || resolveUUID(query.clusterId, scopedVars) !== undefined;
  }
  if (field === 'workloadId') {
    return resolveUUID(query.workloadId, scopedVars) !== undefined;
  }
  return definition.requiredFields?.includes(field) ? resolvedScalar(query[field], scopedVars) !== undefined : true;
}

export function isReportQueryValid(query: CastQuery, scopedVars?: ScopedVars): boolean {
  const definition = reportDefinitions[query.queryType];
  if (!definition) {
    return false;
  }
  if (definition.cluster === 'node') {
    const kind = resolvedScalar(query.workloadKind, scopedVars);
    if (kind !== 'node' && kind !== 'disk') {
      return false;
    }
  }
  return (definition.fields ?? []).every((field) => isReportFieldValid(query, field, scopedVars));
}

export function queryWithReport(query: CastQuery, queryType: Report): CastQuery {
  const next = { ...query, queryType };
  const definition = reportDefinitions[queryType];
  for (const field of queryFields) {
    if (!definition.fields?.includes(field)) {
      delete next[field];
    }
  }
  if (!definition.useListingPrices) {
    delete next.useListingPrices;
  }
  return next;
}
