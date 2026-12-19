/** A time series chart. A subclass chooses the title, the lines and the unit. */
class Chart {
  static #height = 130;
  static #font = '11px "JetBrains Mono", monospace';
  /** Allowed distances between two ticks of the time axis, in seconds. */
  static #steps = [1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 14400, 43200, 86400];

  #plot;
  #lines;

  constructor(title, lines, format) {
    this.#lines = lines;
    this.element = Dom.create('section', { class: 'chart' }, Dom.create('h3', {}, title));
    this.#plot = new uPlot(this.#options(format), null, this.element);
  }

  update(buffer) {
    this.#plot.setData([buffer.column('t'), ...this.#lines.map(line => buffer.column(line.column))]);
  }

  resize(width) {
    this.#plot.setSize({ width, height: Chart.#height });
  }

  destroy() {
    this.#plot.destroy();
  }

  #options(format) {
    const axis = {
      stroke: Chart.#color('--soft'),
      font: Chart.#font,
      grid: { stroke: Chart.#color('--surface'), width: 1 },
      ticks: { stroke: Chart.#color('--line'), width: 1 },
    };
    return {
      width: 300,
      height: Chart.#height,
      cursor: { show: false },
      legend: { show: this.#lines.length > 1, live: false },
      scales: { y: { range: (plot, low, high) => [0, high > 0 ? high * 1.1 : 1] } },
      axes: [
        {
          ...axis,
          size: 30,
          space: 80,
          incrs: Chart.#steps,
          values: (plot, ticks, index, space, step) => ticks.map(t => Format.time(t, step < 60)),
        },
        { ...axis, size: 88, values: (plot, ticks) => ticks.map(format) },
      ],
      series: [{}, ...this.#lines.map(line => ({
        label: line.label,
        stroke: Chart.#color(line.color),
        width: 1.5,
        points: { show: false },
      }))],
    };
  }

  static #color(property) {
    return getComputedStyle(document.documentElement).getPropertyValue(property).trim();
  }
}

class ThroughputChart extends Chart {
  constructor() {
    super('Throughput', [{ label: 'throughput', column: 'tx', color: '--green' }], Format.byteRate);
  }
}

class LatencyChart extends Chart {
  constructor() {
    super('Latency', [
      { label: 'average', column: 'av', color: '--blue' },
      { label: 'peak', column: 'pk', color: '--red' },
    ], Format.delay);
  }
}

class DropChart extends Chart {
  constructor() {
    super('Dropped packets', [{ label: 'drops', column: 'dr', color: '--red' }], Format.dropRate);
  }
}
