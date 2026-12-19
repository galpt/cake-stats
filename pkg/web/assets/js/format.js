/** Converts numbers and times to text. */
class Format {
  static #counter = new Intl.NumberFormat('en-US');
  static #byteUnits = ['B', 'kB', 'MB', 'GB', 'TB', 'PB', 'EB'];

  /** Returns a finite number, or zero for anything else. */
  static number(value) {
    const n = Number(value);
    return Number.isFinite(n) ? n : 0;
  }

  static count(value) {
    return Format.#counter.format(Format.number(value));
  }

  static bytes(value) {
    let n = Format.number(value);
    let unit = 0;
    // 999.95 would be rounded to 1000.0.
    while (n >= (unit === 0 ? 1000 : 999.95) && unit < Format.#byteUnits.length - 1) {
      n /= 1000;
      unit++;
    }
    return `${unit === 0 ? Math.round(n) : n.toFixed(1)} ${Format.#byteUnits[unit]}`;
  }

  static byteRate(value) {
    return `${Format.bytes(value)}/s`;
  }

  static delay(value) {
    const n = Format.number(value);
    return `${n.toFixed(n < 100 ? 2 : 0)} ms`;
  }

  static dropRate(value) {
    const n = Format.number(value);
    return `${n.toFixed(n < 100 ? 2 : 0)}/s`;
  }

  /** Formats a Unix time in seconds, or returns a dash if there is none. */
  static time(seconds, withSeconds = true) {
    const date = new Date(Format.number(seconds) * 1000);
    if (!seconds || Number.isNaN(date.getTime())) return '–';
    return date.toLocaleTimeString([], {
      hour: '2-digit',
      minute: '2-digit',
      second: withSeconds ? '2-digit' : undefined,
      hourCycle: 'h23',
    });
  }
}
