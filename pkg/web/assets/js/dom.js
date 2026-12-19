/** Creates and updates elements. Text is never interpreted as HTML. */
class Dom {
  static create(tag, attributes = {}, ...children) {
    const element = document.createElement(tag);
    for (const [name, value] of Object.entries(attributes)) element.setAttribute(name, value);
    element.append(...children);
    return element;
  }

  /** Leaves an unchanged text alone, so that a selection in it is kept. */
  static setText(element, text) {
    if (element.textContent !== text) element.textContent = text;
  }
}
