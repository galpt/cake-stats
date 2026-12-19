/** Draws one column of samples as a small graph, next to its last value. */
class Sparkline {
  static #width = 100;
  static #height = 28;
  static #margin = 2;

  #column;
  #format;
  #value = Dom.create('span', { class: 'value' });
  #line = document.createElementNS('http://www.w3.org/2000/svg', 'polyline');

  constructor(label, column, format, style) {
    this.#column = column;
    this.#format = format;
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('viewBox', `0 0 ${Sparkline.#width} ${Sparkline.#height}`);
    svg.setAttribute('aria-hidden', 'true');
    svg.append(this.#line);
    this.element = Dom.create('span', { class: `trend ${style}` },
      Dom.create('span', { class: 'label' }, label), svg, this.#value);
  }

  update(buffer) {
    Dom.setText(this.#value, this.#format(buffer.last(this.#column)));
    this.#line.setAttribute('points', Sparkline.#points(buffer.column(this.#column)));
  }

  static #points(values) {
    if (values.length < 2) return '';
    const highest = values.reduce((a, b) => Math.max(a, b), 0) || 1;
    const width = Sparkline.#width - 2 * Sparkline.#margin;
    const height = Sparkline.#height - 2 * Sparkline.#margin;
    return values.map((value, i) => {
      const x = Sparkline.#margin + (i / (values.length - 1)) * width;
      const y = Sparkline.#margin + (1 - value / highest) * height;
      return `${x.toFixed(1)},${y.toFixed(1)}`;
    }).join(' ');
  }
}

/** Turns red while the last value is above zero. */
class AlarmSparkline extends Sparkline {
  update(buffer) {
    super.update(buffer);
    const alarm = buffer.last('dr') > 0;
    this.element.classList.toggle('bad', alarm);
    this.element.classList.toggle('good', !alarm);
  }
}
