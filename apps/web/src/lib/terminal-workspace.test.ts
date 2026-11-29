import test from 'node:test';
import assert from 'node:assert/strict';
import { parseTerminalWorkspace, serializeTerminalWorkspace } from './terminal-workspace.ts';

test('round trips tab order, host selection and active tab without session data', () => {
  const state = { tabs: [{ id: 'a', hostId: 'host-1', label: 'Prod' }, { id: 'b', hostId: 'host-2', label: 'Dev' }], activeId: 'b' };
  assert.deepEqual(parseTerminalWorkspace(serializeTerminalWorkspace(state)), state);
});

test('rejects malformed storage and caps restored tabs', () => {
  assert.deepEqual(parseTerminalWorkspace('{broken'), null);
  const tabs = Array.from({ length: 10 }, (_, i) => ({ id: `t${i}`, hostId: `h${i}`, label: `Host ${i}` }));
  const restored = parseTerminalWorkspace(JSON.stringify({ tabs, activeId: 't9' }));
  assert.equal(restored?.tabs.length, 8);
  assert.equal(restored?.activeId, 't0');
});

test('drops invalid and duplicate tab records and repairs active id', () => {
  const restored = parseTerminalWorkspace(JSON.stringify({ tabs: [{ id: 'x', hostId: 'h', label: 'X' }, { id: 'x', hostId: 'h2', label: 'dup' }, { id: '', hostId: 'h', label: 'bad' }], activeId: 'missing' }));
  assert.deepEqual(restored, { tabs: [{ id: 'x', hostId: 'h', label: 'X' }], activeId: 'x' });
});
