import test from 'node:test';
import assert from 'node:assert/strict';
import { filterMonitoringRows } from './monitoring-filters.ts';

test('filterMonitoringRows returns every row when the query is empty', () => {
  const rows = [{ name: 'nginx' }, { name: 'postgres' }];
  assert.deepEqual(filterMonitoringRows(rows, '', row => row.name), rows);
});

test('filterMonitoringRows searches case-insensitively and trims whitespace', () => {
  const rows = [{ name: 'nginx' }, { name: 'PostgreSQL' }, { name: 'redis' }];
  assert.deepEqual(filterMonitoringRows(rows, '  POST ', row => row.name), [rows[1]]);
});
