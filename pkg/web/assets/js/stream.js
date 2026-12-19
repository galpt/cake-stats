/** Receives messages from the server, and reconnects after any failure. */
class Stream {
  static #retryDelay = 3000;
  static #patience = 15000;

  #url;
  #handlers;
  #source;
  #timer;
  #interval = 0;

  /** The handlers are onState(state), onOpen() and onMessage(message). */
  constructor(url, handlers) {
    this.#url = url;
    this.#handlers = handlers;
    this.#connect();
  }

  #connect() {
    this.#source = new EventSource(this.#url);
    this.#source.onopen = () => {
      this.#handlers.onState('connected');
      this.#handlers.onOpen();
    };
    this.#source.onerror = () => this.#reconnect();
    this.#source.onmessage = event => {
      const message = JSON.parse(event.data);
      this.#interval = Format.number(message.interval_ms);
      this.#watch();
      this.#handlers.onMessage(message);
    };
    this.#watch();
  }

  /** Reconnects if the server falls silent, as a lost link raises no error. */
  #watch() {
    clearTimeout(this.#timer);
    this.#timer = setTimeout(() => this.#reconnect(), 3 * this.#interval + Stream.#patience);
  }

  #reconnect() {
    this.#source.close();
    this.#handlers.onState('reconnecting');
    clearTimeout(this.#timer);
    this.#timer = setTimeout(() => this.#connect(), Stream.#retryDelay);
  }
}
