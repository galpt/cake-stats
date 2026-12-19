/** A row of the tin table, named after a field in the output of tc. */
class Row {
  #field;
  #cells;

  constructor(field, columns, group) {
    this.#field = field;
    this.#cells = Array.from({ length: columns }, () => Dom.create('td'));
    const heading = Dom.create('th', { scope: 'row' });
    if (group) heading.append(Dom.create('span', { class: 'group-name' }, group));
    heading.append(field);
    this.element = Dom.create('tr', group ? { class: 'group' } : {}, heading, ...this.#cells);
  }

  update(tins) {
    this.#cells.forEach((cell, i) => this.render(cell, tins[i][this.#field]));
  }

  render(cell, value) {
    Dom.setText(cell, this.format(value));
  }

  format(value) {
    return value || '–';
  }
}

class CountRow extends Row {
  format(value) {
    return Format.count(value);
  }
}

class BytesRow extends Row {
  format(value) {
    return Format.bytes(value);
  }
}

/** Shows any count above zero in red. */
class AlarmRow extends CountRow {
  render(cell, value) {
    super.render(cell, value);
    cell.className = value > 0 ? 'bad' : 'good';
  }
}

/** The statistics of every tin, with one column per tin. */
class TinTable {
  static #groups = [
    ['Shaping', [[Row, 'thresh'], [Row, 'target'], [Row, 'interval']]],
    ['Latency', [[Row, 'pk_delay'], [Row, 'av_delay'], [Row, 'sp_delay']]],
    ['Queue', [[Row, 'backlog'], [CountRow, 'pkts'], [BytesRow, 'bytes']]],
    ['Hash', [[CountRow, 'way_inds'], [CountRow, 'way_miss'], [CountRow, 'way_cols']]],
    ['Congestion', [[AlarmRow, 'drops'], [CountRow, 'marks'], [CountRow, 'ack_drop']]],
    ['Flows', [[CountRow, 'sp_flows'], [CountRow, 'bk_flows'], [CountRow, 'un_flows']]],
    ['Packets', [[CountRow, 'max_len'], [CountRow, 'quantum']]],
  ];

  #layout = '';
  #rows = [];

  element = Dom.create('div', { class: 'scroll', tabindex: '0', role: 'region', 'aria-label': 'Statistics per tin' });

  update(tins) {
    this.element.hidden = tins.length === 0;
    const layout = JSON.stringify(tins.map(tin => tin.name));
    if (layout !== this.#layout) {
      this.#layout = layout;
      this.#build(tins);
    }
    for (const row of this.#rows) row.update(tins);
  }

  #build(tins) {
    this.#rows = TinTable.#groups.flatMap(([group, rows]) =>
      rows.map(([Type, field], i) => new Type(field, tins.length, i === 0 ? group : '')));
    const headings = tins.map(tin => Dom.create('th', { scope: 'col' }, tin.name || '–'));
    this.element.replaceChildren(Dom.create('table', {},
      Dom.create('thead', {}, Dom.create('tr', {}, Dom.create('th', { scope: 'col' }, 'Field'), ...headings)),
      Dom.create('tbody', {}, ...this.#rows.map(row => row.element))));
  }
}
