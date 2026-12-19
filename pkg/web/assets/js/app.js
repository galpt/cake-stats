/** Connects the server to the page. */
class Dashboard {
  #main = document.getElementById('cards');
  #count = document.getElementById('count');
  #status = document.getElementById('status');
  #updated = document.getElementById('updated');
  #error = document.getElementById('error');
  #notice = document.getElementById('notice');
  #store = new SampleStore();
  #dialog = new HistoryDialog();
  #cards = new Map();
  #message;
  #scheduled = false;

  constructor() {
    new Stream(Dashboard.#url('events'), {
      onState: state => {
        Dom.setText(this.#status, state);
        this.#status.dataset.state = state;
      },
      onOpen: () => this.#loadHistory(),
      onMessage: message => this.#receive(message),
    });
  }

  /** Resolves a path below the page, which a reverse proxy can serve at
      "/name" as well as "/name/". */
  static #url(path) {
    return `${location.origin}${location.pathname.replace(/\/*$/, '/')}${path}`;
  }

  async #loadHistory() {
    try {
      const response = await fetch(Dashboard.#url('api/history'));
      if (!response.ok) throw new Error(`HTTP status ${response.status}`);
      for (const [id, samples] of Object.entries(await response.json())) this.#store.seed(id, samples);
      this.#schedule();
    } catch (error) {
      console.warn('The history could not be loaded.', error);
    }
  }

  #receive(message) {
    this.#message = message;
    this.#store.capacity = message.history_capacity;
    for (const stats of message.interfaces) {
      this.#store.add(stats.id, {
        t: message.updated_at,
        tx: stats.tx_bytes_per_s,
        av: stats.max_av_delay_ms,
        pk: stats.max_pk_delay_ms,
        dr: stats.drops_per_s,
      });
    }
    this.#store.retain(new Set(message.interfaces.map(stats => stats.id)));
    this.#schedule();
  }

  /** Draws once per frame at most, and not at all in a hidden tab. */
  #schedule() {
    if (this.#scheduled || !this.#message) return;
    this.#scheduled = true;
    requestAnimationFrame(() => {
      this.#scheduled = false;
      this.#render(this.#message);
    });
  }

  #render({ interfaces, updated_at: updatedAt, error }) {
    const names = new Set(interfaces.map(stats => stats.interface));
    Dom.setText(this.#count, `${names.size} ${names.size === 1 ? 'interface' : 'interfaces'}`);
    Dom.setText(this.#updated, Format.time(updatedAt));
    this.#error.hidden = !error;
    Dom.setText(this.#error, error ? `The statistics could not be updated: ${error}` : '');
    this.#notice.hidden = interfaces.length > 0;
    Dom.setText(this.#notice, updatedAt
      ? 'No CAKE instance was found. One will appear here as soon as it is added.'
      : 'Waiting for data…');
    this.#renderCards(interfaces);
    this.#dialog.update(this.#store);
  }

  #renderCards(interfaces) {
    const ids = new Set(interfaces.map(stats => stats.id));
    for (const [id, card] of this.#cards) {
      if (ids.has(id)) continue;
      card.element.remove();
      this.#cards.delete(id);
    }
    interfaces.forEach((stats, i) => {
      const card = this.#card(stats);
      card.update(stats, this.#store.get(stats.id));
      const current = this.#main.children[i];
      if (current !== card.element) this.#main.insertBefore(card.element, current ?? null);
    });
  }

  #card({ id, interface: name }) {
    if (!this.#cards.has(id)) {
      this.#cards.set(id, new Card(() => this.#dialog.open(id, name, this.#store)));
    }
    return this.#cards.get(id);
  }
}

new Dashboard();
