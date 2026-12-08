// Geometry extractor injected into the Chrome-side copy of a fixture.
// Walks every element, computes a stable path, the border-box size and
// the position relative to the parent element, then writes JSON into
// <pre id="__boxdump"> so `chrome --headless --dump-dom` can return it.
(function () {
  function pathOf(el) {
    var parts = [];
    var cur = el;
    while (cur && cur.nodeType === 1) {
      var idx = 0;
      var sib = cur.previousElementSibling;
      while (sib) { if (sib.tagName === cur.tagName) idx++; sib = sib.previousElementSibling; }
      parts.unshift(cur.tagName.toLowerCase() + '[' + idx + ']');
      cur = cur.parentElement;
    }
    return parts.join('/');
  }
  function collect() {
    var out = [];
    var all = document.querySelectorAll('*');
    for (var i = 0; i < all.length; i++) {
      var el = all[i];
      if (el.id === '__boxdump') continue;
      var r = el.getBoundingClientRect();
      var pr = null;
      if (el.parentElement) {
        var p = el.parentElement.getBoundingClientRect();
        pr = { x: r.left - p.left, y: r.top - p.top };
      }
      var lines = 0;
      try { lines = el.getClientRects().length; } catch (e) { /* ignore */ }
      out.push({
        path: pathOf(el),
        id: el.id || '',
        tag: el.tagName.toLowerCase(),
        w: r.width, h: r.height,
        x: r.left + window.scrollX, y: r.top + window.scrollY,
        rel: pr,
        rects: lines
      });
    }
    var pre = document.createElement('pre');
    pre.id = '__boxdump';
    pre.textContent = JSON.stringify({ pageH: document.documentElement.scrollHeight, boxes: out });
    document.body.appendChild(pre);
  }
  if (document.readyState === 'complete') collect();
  else window.addEventListener('load', collect);
})();
