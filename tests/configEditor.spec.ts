import { test, expect } from '@grafana/plugin-e2e';

test('shows region and secure API key configuration', async ({ createDataSourceConfigPage, page }) => {
  await createDataSourceConfigPage({ type: 'largefish978-radar-datasource' });
  await expect(page.getByLabel('Region', { exact: true })).toHaveValue('us');
  await expect(page.getByLabel('API key', { exact: true })).toBeVisible();
});
