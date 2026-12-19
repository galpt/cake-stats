/** Shows the charts of one CAKE instance on top of the page. */
class HistoryDialog {
  #element = document.getElementById('dialog');
  #title = document.getElementById('dialog-title');
  #notice = document.getElementById('dialog-notice');
  #body = document.getElementById('dialog-charts');
  #observer = new ResizeObserver(() => this.#resize());
  #charts = [];
  #id;

  constructor() {
    document.getElementById('dialog-close').addEventListener('click', () => this.#element.close());
    // The panel covers the whole dialog, so only the backdrop is left.
    this.#element.addEventListener('click', event => {
      if (event.target === this.#element) this.#element.close();
    });
    // The browser also closes the dialog itself when Escape is pressed.
    this.#element.addEventListener('close', () => this.#clear());
    this.#observer.observe(this.#element);
  }

  open(id, name, store) {
    this.#id = id;
    Dom.setText(this.#title, `History of ${name}`);
    this.#element.showModal();
    this.update(store);
  }

  update(store) {
    if (!this.#element.open) return;
    const buffer = store.get(this.#id);
    const ready = buffer !== undefined && buffer.length > 1;
    this.#notice.hidden = ready;
    this.#body.hidden = !ready;
    if (!ready) {
      Dom.setText(this.#notice, buffer ? 'Waiting for more samples…' : 'This CAKE instance no longer exists.');
      return;
    }
    if (this.#charts.length === 0) {
      this.#charts = [new ThroughputChart(), new LatencyChart(), new DropChart()];
      this.#body.append(...this.#charts.map(chart => chart.element));
      this.#resize();
    }
    for (const chart of this.#charts) chart.update(buffer);
  }

  #resize() {
    const style = getComputedStyle(this.#body);
    const width = this.#body.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
    if (width > 0) for (const chart of this.#charts) chart.resize(Math.floor(width));
  }

  #clear() {
    for (const chart of this.#charts) chart.destroy();
    this.#charts = [];
    this.#body.replaceChildren();
  }
}
