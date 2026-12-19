/** A value with an optional label. It is hidden while the value is empty. */
class Fact {
  #read;
  #value = Dom.create('span');

  constructor(tag, label, read) {
    this.#read = read;
    this.element = Dom.create(tag);
    if (label) this.element.append(Dom.create('span', { class: 'muted' }, label), ' ');
    this.element.append(this.#value);
  }

  update(stats) {
    const text = this.#read(stats);
    this.element.hidden = !text;
    Dom.setText(this.#value, text || '');
  }

  /** Shows the value in green or red. */
  mark(alarm) {
    this.#value.className = alarm ? 'bad' : 'good';
  }
}

/** A count that should stay at zero. */
class AlarmFact extends Fact {
  #field;

  constructor(tag, label, field) {
    super(tag, label, stats => Format.count(stats[field]));
    this.#field = field;
  }

  update(stats) {
    super.update(stats);
    this.mark(stats[this.#field] > 0);
  }
}

/** Shows one CAKE instance. */
class Card {
  static #range(low, high) {
    return low && `${low}–${high}`;
  }

  #name = Dom.create('h2');
  #direction = Dom.create('span');
  #table = new TinTable();
  #button;
  #sparklines = [
    new Sparkline('Throughput', 'tx', Format.byteRate, 'good'),
    new Sparkline('Latency', 'av', Format.delay, 'delay'),
    new AlarmSparkline('Drops', 'dr', Format.dropRate, 'good'),
  ];
  #options = [
    new Fact('li', 'parent', s => s.parent),
    new Fact('li', 'bandwidth', s => s.bandwidth),
    new Fact('li', 'mode', s => s.diffserv_mode),
    new Fact('li', 'rtt', s => s.rtt),
    new Fact('li', 'overhead', s => s.overhead),
    new Fact('li', 'mpu', s => s.mpu),
    new Fact('li', '', s => s.dual_mode),
    new Fact('li', '', s => (s.nat_enabled ? 'nat' : 'nonat')),
    new Fact('li', '', s => (s.wash_enabled ? 'wash' : 'nowash')),
    new Fact('li', '', s => s.atm_mode),
    new Fact('li', 'fwmark', s => s.fwmark_mask),
    new Fact('li', 'memlimit', s => s.memlimit),
  ];
  #totals = [
    new Fact('div', 'sent', s => Format.bytes(s.sent_bytes)),
    new Fact('div', 'packets', s => Format.count(s.sent_pkts)),
    new AlarmFact('div', 'dropped', 'dropped'),
    new Fact('div', 'overlimits', s => Format.count(s.overlimits)),
    new Fact('div', 'requeues', s => Format.count(s.requeues)),
    new Fact('div', 'backlog', s => `${s.backlog_bytes || '0b'} / ${Format.count(s.backlog_pkts)}p`),
    new Fact('div', 'memory', s => s.memory_used && `${s.memory_used} of ${s.memory_total}`),
    new Fact('div', 'capacity', s => s.capacity_estimate),
    new Fact('div', 'packet size', s => Card.#range(s.min_net_size, s.max_net_size)),
    new Fact('div', 'adjusted size', s => Card.#range(s.min_adj_size, s.max_adj_size)),
    new Fact('div', 'header offset', s => s.avg_hdr_offset),
  ];

  constructor(onOpen) {
    this.#button = Dom.create('button', { type: 'button', class: 'trends' },
      ...this.#sparklines.map(sparkline => sparkline.element),
      Dom.create('span', { class: 'hint' }, 'Show history ▸'));
    this.#button.addEventListener('click', onOpen);
    this.element = Dom.create('section', { class: 'card' },
      this.#button,
      Dom.create('div', { class: 'title' }, this.#name, this.#direction,
        Dom.create('ul', { class: 'options' }, ...this.#options.map(fact => fact.element))),
      Dom.create('div', { class: 'totals' }, ...this.#totals.map(fact => fact.element)),
      this.#table.element);
  }

  update(stats, buffer) {
    Dom.setText(this.#name, stats.interface);
    this.#button.title = `Show the history of ${stats.interface}`;
    const ingress = stats.direction === 'ingress';
    Dom.setText(this.#direction, ingress ? 'Ingress' : 'Egress');
    this.#direction.className = ingress ? 'direction ingress' : 'direction';
    for (const fact of [...this.#options, ...this.#totals]) fact.update(stats);
    for (const sparkline of this.#sparklines) sparkline.update(buffer);
    this.#table.update(stats.tiers ?? []);
  }
}
