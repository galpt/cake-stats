// Tests the parts of the web interface that do not need a browser.
// Run with "node --test pkg/web/tests/*.test.js".
'use strict';

const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const { join } = require('node:path');
const test = require('node:test');

const source = ['format.js', 'samples.js']
  .map(name => readFileSync(join(__dirname, '../assets/js', name), 'utf8'))
  .join('\n');
const { Format, SampleBuffer, SampleStore } =
  new Function(`${source}; return { Format, SampleBuffer, SampleStore };`)();

const sample = t => ({ t, tx: t * 10, av: 0, pk: 0, dr: 0 });
const times = buffer => buffer.column('t');

test('bytes', () => {
  for (const [value, text] of [
    [0, '0 B'], [999, '999 B'], [1000, '1.0 kB'], [999949, '999.9 kB'], [999999, '1.0 MB'],
    [1.5e9, '1.5 GB'], [2 ** 64, '18.4 EB'], [undefined, '0 B'], [NaN, '0 B'], ['x', '0 B'],
  ]) assert.equal(Format.bytes(value), text);
});

test('other formats', () => {
  assert.equal(Format.count(1234567), '1,234,567');
  assert.equal(Format.count(null), '0');
  assert.equal(Format.delay(0.016), '0.02 ms');
  assert.equal(Format.delay(1234.5), '1235 ms');
  assert.equal(Format.dropRate(Infinity), '0.00/s');
  assert.equal(Format.time(0), '–');
  assert.equal(Format.time(1e300), '–');
  assert.match(Format.time(1000.5), /^\d\d:\d\d:40$/);
  assert.match(Format.time(1000, false), /^\d\d:\d\d$/);
});

test('a buffer keeps the newest samples', () => {
  const buffer = new SampleBuffer(3);
  [1, 2, 2, 3, 4].forEach(t => buffer.add(sample(t)));
  assert.deepEqual(times(buffer), [2, 3, 4]);
  assert.equal(buffer.last('tx'), 40);
  buffer.capacity = 2;
  assert.deepEqual(times(buffer), [3, 4]);
});

test('a buffer starts again when the clock is set back', () => {
  const buffer = new SampleBuffer(5);
  [100, 101, 7, 8].forEach(t => buffer.add(sample(t)));
  assert.deepEqual(times(buffer), [7, 8]);
});

test('history from the server goes before live samples', () => {
  const buffer = new SampleBuffer(5);
  [4, 5].forEach(t => buffer.add(sample(t)));
  buffer.seed([2, 3, 4].map(sample));
  assert.deepEqual(times(buffer), [2, 3, 4, 5]);
  assert.deepEqual(buffer.column('tx'), [20, 30, 40, 50]);
  buffer.seed([]);
  assert.deepEqual(times(buffer), [2, 3, 4, 5]);
});

test('an ID can equal the name of an object member', () => {
  const store = new SampleStore();
  for (const id of ['__proto__', 'constructor', 'toString']) {
    assert.equal(store.get(id), undefined);
    store.add(id, sample(1));
    assert.equal(store.get(id).length, 1);
  }
  store.retain(new Set(['constructor']));
  assert.equal(store.get('__proto__'), undefined);
  assert.equal(store.get('constructor').length, 1);
});
