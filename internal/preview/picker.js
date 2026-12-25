// Installed only in served live previews and live apps; never written into project files.
var stopPicking;
function pickElement(token, origin) {
  if (stopPicking) stopPicking();
  if (typeof token !== "string" || !token) return;
  var box = document.createElement("div");
  box.setAttribute("aria-hidden", "true");
  box.style.cssText = "position:fixed;display:none;z-index:2147483647;pointer-events:none;outline:2px solid #bd5033;background:rgba(189,80,51,.08)";
  document.documentElement.appendChild(box);
  function highlight(el) {
    if (!(el instanceof Element)) return;
    var r = el.getBoundingClientRect();
    Object.assign(box.style, {display:"block", left:r.left+"px", top:r.top+"px", width:r.width+"px", height:r.height+"px"});
  }
  function over(e) { highlight(e.target); }
  function locate(el) {
    var parts = [];
    for (; el && el.nodeType === 1; el = el.parentElement) {
      var tag = el.localName.toLowerCase(), index = 1;
      if (!/^[a-z][a-z0-9-]*$/.test(tag)) return "";
      for (var prev = el.previousElementSibling; prev; prev = prev.previousElementSibling)
        if (prev.localName === el.localName) index++;
      parts.unshift(tag + ":nth-of-type(" + index + ")");
    }
    return parts.join(" > ");
  }
  // Where a React app's own code created the element and its owners, nearest
  // first. React keeps this in development builds, as the dev server runs.
  // Safari's engine drops the frame of a component that returns the element
  // directly; the component's name is sent instead.
  function sources(el) {
    var found = [], key;
    for (; el; el = el.parentElement) {
      key = Object.keys(el).find(function (k) { return k.indexOf("__reactFiber$") === 0; });
      if (key) break;
    }
    for (var node = key && el[key], n = 0; node && n < 40 && found.length < 12; node = node._debugOwner, n++) {
      var owner = node._debugOwner, before = found.length;
      if (!owner && before) break; // where the app is mounted
      var old = node._debugSource;
      if (old && typeof old.fileName === "string" && old.fileName.indexOf("/node_modules/") < 0) {
        found.push({path:old.fileName, line:old.lineNumber, original:true});
        continue;
      }
      var stack = String(node._debugStack && node._debugStack.stack || ""), frame = /(https?:\/\/[^\s()@]+):(\d+):(\d+)/g, m;
      while ((m = frame.exec(stack))) {
        var url = new URL(m[1]);
        if (url.origin !== location.origin || /^\/(node_modules\/|@)/.test(url.pathname)) continue;
        found.push({path:decodeURI(url.pathname), line:+m[2], column:+m[3]});
        break;
      }
      var type = owner && owner.type, name = type && (type.name || type.render && type.render.name);
      if (found.length === before && typeof name === "string") found.push({component:name});
    }
    return found;
  }
  function pick(el) {
    // Only the element's address leaves the preview, never input values or page text.
    var selector = el ? locate(el) : "", from = [];
    try { from = el ? sources(el) : []; } catch (e) {}
    parent.postMessage({source:"pidesigner-preview", type:"element-picked", token:token,
      pathname:location.pathname, selector:selector, sources:from}, origin);
  }
  function block(e) { e.preventDefault(); e.stopImmediatePropagation(); }
  function click(e) { block(e); pick(e.target); }
  function key(e) {
    if (e.key === "Escape") { block(e); stopPicking(); pick(null); }
    else if (e.key === "Enter") { block(e); pick(document.activeElement); }
  }
  var listeners = {pointerover:over, focusin:over, pointerdown:block, pointerup:block, mousedown:block, mouseup:block, click:click, keydown:key};
  stopPicking = function () {
    Object.keys(listeners).forEach(function (name) { window.removeEventListener(name, listeners[name], true); });
    box.remove(); stopPicking = null;
  };
  Object.keys(listeners).forEach(function (name) { window.addEventListener(name, listeners[name], true); });
}
// Outlines the picked elements and numbers them. An empty selector keeps its
// number for an element on another page. Elements are looked up again when the
// app replaces them.
var marks = [], marking;
function markElements(selectors, scale) {
  marks.forEach(function (m) { m.box.remove(); });
  var unit = 1 / Math.min(1, Math.max(.1, +scale || 1)); // the canvas shrinks the page, not the numbers
  marks = (Array.isArray(selectors) ? selectors : []).slice(0, 9).map(function (selector, i) {
    var box = document.createElement("div"), number = document.createElement("div");
    box.setAttribute("aria-hidden", "true");
    box.setAttribute("data-pidesigner-mark", i + 1);
    box.style.cssText = "all:initial;position:fixed;display:none;z-index:2147483646;pointer-events:none;outline:" + 2 * unit + "px solid #bd5033";
    number.textContent = i + 1;
    number.style.cssText = "all:initial;position:absolute;left:" + -2 * unit + "px;background:#bd5033;color:#fff;text-align:center;font:600 " + 11 * unit + "px/" + 17 * unit + "px -apple-system,sans-serif;width:" + 17 * unit + "px;height:" + 17 * unit + "px";
    box.appendChild(number);
    document.documentElement.appendChild(box);
    return {selector:typeof selector === "string" ? selector : "", box:box, number:number, size:17 * unit};
  });
  if (!marking) follow();
}
function follow() {
  marking = marks.length > 0 && requestAnimationFrame(follow);
  marks.forEach(function (m) {
    if (!m.selector) return;
    if (!m.el || !m.el.isConnected) try { m.el = document.querySelector(m.selector); } catch (e) { m.selector = ""; }
    var r = m.el && m.el.getBoundingClientRect(), shown = r && (r.width || r.height);
    m.box.style.display = shown ? "block" : "none";
    if (shown) Object.assign(m.box.style, {left:r.left+"px", top:r.top+"px", width:r.width+"px", height:r.height+"px"});
    // Above the element, so it does not cover its text, unless that is off the page.
    m.number.style.top = (shown && r.top >= m.size ? -m.size : 0) + "px";
  });
}
