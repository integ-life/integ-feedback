/* Integ feedback: the one line a site adds. Docs: github.com/integ-life/integ-feedback docs/widget.md
   Small on purpose: it draws the button; the panel (embed-panel.js) is fetched on the first click. */
(() => {
  'use strict';
  if (window.IntegFeedback || !window.customElements) return;
  const script = document.currentScript;
  const api = script && script.src ? new URL(script.src).origin : 'https://discuss.integ.life';
  const LABELS = { en: 'Feedback', zh: '反馈', es: 'Comentarios', hi: 'प्रतिक्रिया', ar: 'ملاحظات', ja: 'フィードバック', id: 'Masukan', fr: 'Avis' };
  const FAILED = { en: 'Could not open. Try again', zh: '没打开，再试一次', es: 'No se pudo abrir. Reintentar', hi: 'नहीं खुला, फिर कोशिश करें', ar: 'تعذّر الفتح، أعد المحاولة', ja: '開けませんでした。もう一度', id: 'Gagal dibuka. Coba lagi', fr: 'Ouverture impossible. Réessayer' };
  const langOf = (value) => { const code = String(value || document.documentElement.lang || 'en').toLowerCase().split(/[-_]/)[0]; return LABELS[code] ? code : 'en'; };

  let panel, tries = 0, opened = null;
  const load = () => panel || (panel = import(`${api}/v1/embed-panel.js?v=__PANEL_VERSION__${tries ? `&retry=${tries}` : ''}`).catch((error) => { panel = undefined; tries++; throw error; }));

  // While the panel is open, keys belong to it. Listening on the window in the capture phase comes before the page's
  // own shortcuts; typing, Tab and Esc still work because only the page's listeners are skipped, not the browser's action.
  const held = new Set();
  const guard = (event) => {
    if (event.type === 'keyup') { if (held.delete(event.code)) event.stopImmediatePropagation(); return; } // a key pressed before opening may still be released
    if (opened) held.add(event.code);
    else if (!(event.repeat && held.has(event.code))) { held.delete(event.code); return; }
    event.stopImmediatePropagation();
  };
  for (const type of ['keydown', 'keypress', 'keyup']) window.addEventListener(type, guard, true);

  /**
   * open({ item, lang, theme, version, onOpen, onClose }) → Promise<boolean>. onOpen runs just before the panel shows and
   * onClose exactly once after it is gone, however it was closed. Rejects when the panel cannot be loaded (onOpen has not run).
   */
  async function open(options = {}) {
    if (opened) return false;
    const mod = await load();
    if (opened) return false;
    opened = options;
    const done = () => { if (opened !== options) return; opened = null; if (options.onClose) options.onClose(); };
    try {
      if (options.onOpen) options.onOpen();
      mod.show({ ...options, api, lang: langOf(options.lang), onClose: done });
    } catch (error) { done(); throw error; }
    return true;
  }
  window.IntegFeedback = { open, get isOpen() { return !!opened; } };

  class IntegFeedbackButton extends HTMLElement {
    static get observedAttributes() { return ['lang', 'placement']; }
    connectedCallback() {
      if (!this.shadowRoot) {
        this.attachShadow({ mode: 'open' }).innerHTML = `<style>
:host{display:block;margin:12px 0;color:inherit;font:14px/1.4 system-ui,-apple-system,sans-serif}
:host([placement=corner]){position:fixed;margin:0;inset-block-end:max(10px,env(safe-area-inset-bottom));inset-inline-end:10px;z-index:40}
button{display:inline-flex;align-items:center;gap:7px;min-height:44px;padding:0 14px;font:inherit;color:inherit;background:transparent;border:1px solid color-mix(in srgb,currentColor 28%,transparent);border-radius:10px;cursor:pointer;touch-action:manipulation}
button:hover{border-color:currentColor}button:focus-visible{outline:2px solid currentColor;outline-offset:2px}
:host([placement=corner]) button{background:#fffd;color:#1c2430;border-color:#0002}
svg{flex:none}@media print{:host{display:none!important}}</style><button type="button"><svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" aria-hidden="true"><path d="M4 5h16v11H10l-5 4v-4H4z"/></svg><span></span></button>`;
        this.shadowRoot.querySelector('button').addEventListener('click', () => this.press());
      }
      this.paint();
    }
    attributeChangedCallback() { this.paint(); }
    paint(texts = LABELS) { const span = this.shadowRoot && this.shadowRoot.querySelector('span'); if (span) span.textContent = texts[langOf(this.getAttribute('lang'))]; }
    press() {
      this.paint();
      open({ item: this.getAttribute('item') || '', lang: this.getAttribute('lang') || '', theme: this.getAttribute('theme') || '' }).catch(() => this.paint(FAILED));
    }
  }
  customElements.define('integ-feedback', IntegFeedbackButton);

  // The one-line install: no <integ-feedback> on the page → put one at the end of the footer, or in the corner of a page
  // without one. data-placement="manual" leaves it to the site.
  const placement = (script && script.dataset.placement) || 'auto';
  if (placement === 'manual') return;
  const place = () => {
    if (document.querySelector('integ-feedback') || !document.body) return;
    const button = document.createElement('integ-feedback');
    for (const name of ['item', 'lang', 'theme']) if (script && script.dataset[name]) button.setAttribute(name, script.dataset[name]);
    const footers = document.querySelectorAll('footer');
    const footer = placement === 'corner' ? null : footers[footers.length - 1];
    if (!footer) button.setAttribute('placement', 'corner');
    (footer || document.body).append(button);
  };
  if (document.readyState === 'complete') place(); else window.addEventListener('load', place, { once: true });
})();
