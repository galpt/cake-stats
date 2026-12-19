/** Holds the recent samples of one CAKE instance, in order of time. */
class SampleBuffer {
  static #names = ['t', 'tx', 'av', 'pk', 'dr'];

  #columns;
  #capacity;

  constructor(capacity) {
    this.#capacity = capacity;
    this.#clear();
  }

  #clear() {
    this.#columns = Object.fromEntries(SampleBuffer.#names.map(name => [name, []]));
  }

  get length() {
    return this.#columns.t.length;
  }

  set capacity(value) {
    this.#capacity = value;
    this.#trim();
  }

  column(name) {
    return this.#columns[name];
  }

  last(name) {
    return this.#columns[name].at(-1) ?? 0;
  }

  /** Adds a sample. A repeated one is ignored. */
  add(sample) {
    const time = Format.number(sample.t);
    if (time === 0 || (this.length > 0 && time === this.last('t'))) return;
    // The clock of the device was set back, so the older samples are invalid.
    if (time < this.last('t')) this.#clear();
    for (const name of SampleBuffer.#names) this.#columns[name].push(Format.number(sample[name]));
    this.#trim();
  }

  /** Puts samples from the server before the newer ones received live. */
  seed(samples) {
    const end = Format.number(samples.at(-1)?.t);
    const live = this.#columns;
    this.#clear();
    for (const sample of samples) this.add(sample);
    live.t.forEach((t, i) => {
      if (t > end) this.add(Object.fromEntries(SampleBuffer.#names.map(name => [name, live[name][i]])));
    });
  }

  #trim() {
    const excess = this.length - this.#capacity;
    if (excess > 0) for (const name of SampleBuffer.#names) this.#columns[name].splice(0, excess);
  }
}

/** Holds the samples of every CAKE instance, by ID. */
class SampleStore {
  #buffers = new Map();
  #capacity = 300;

  get(id) {
    return this.#buffers.get(id);
  }

  set capacity(value) {
    if (!(value > 0) || value === this.#capacity) return;
    this.#capacity = value;
    for (const buffer of this.#buffers.values()) buffer.capacity = value;
  }

  add(id, sample) {
    this.#open(id).add(sample);
  }

  seed(id, samples) {
    this.#open(id).seed(samples);
  }

  /** Drops the instances whose ID is not in the given set. */
  retain(ids) {
    for (const id of this.#buffers.keys()) if (!ids.has(id)) this.#buffers.delete(id);
  }

  #open(id) {
    if (!this.#buffers.has(id)) this.#buffers.set(id, new SampleBuffer(this.#capacity));
    return this.#buffers.get(id);
  }
}
