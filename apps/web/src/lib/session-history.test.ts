import test from 'node:test';
import assert from 'node:assert/strict';
import { normalizeSessionHistory, type TerminalSessionHistoryItem } from './session-history.ts';

const row = (overrides: Partial<TerminalSessionHistoryItem> = {}): TerminalSessionHistoryItem => ({ id: 's1', host_id: 'h1', host_name: 'Production', state: 'closed', started_at: '2026-11-29T10:00:00Z', ...overrides });

test('normalizes API history and preserves terminal states', () => {
  assert.deepEqual(normalizeSessionHistory([row(), row({ id: 's2', state: 'failed' })]), [row(), row({ id: 's2', state: 'failed' })]);
});

test('drops malformed and duplicate history records', () => {
  assert.deepEqual(normalizeSessionHistory([row(), row(), { ...row(), id: '' }, { ...row(), id: 's3', started_at: 'not-a-date' }]), [row()]);
});

test('caps history at the newest thirty records', () => {
  const rows = Array.from({ length: 35 }, (_, i) => row({ id: `s${i}` }));
  assert.equal(normalizeSessionHistory(rows).length, 30);
});
