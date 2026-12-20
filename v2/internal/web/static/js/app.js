/* Helpers seguros compartidos (cero innerHTML con datos de usuario) */
window.OTIC = (function () {
  function el(tag, attrs, children) {
    const node = document.createElement(tag);
    if (attrs) {
      for (const [k, v] of Object.entries(attrs)) {
        if (v === null || v === undefined || v === false) continue;
        if (k === "class") node.className = v;
        else if (k === "text") node.textContent = String(v);
        else if (k.startsWith("on") && typeof v === "function") node.addEventListener(k.slice(2), v);
        else if (v === true) node.setAttribute(k, "");
        else node.setAttribute(k, String(v));
      }
    }
    if (children) {
      const list = Array.isArray(children) ? children : [children];
      for (const c of list) {
        if (c === null || c === undefined || c === false) continue;
        node.appendChild(typeof c === "string" || typeof c === "number" ? document.createTextNode(String(c)) : c);
      }
    }
    return node;
  }

  function clear(node) {
    while (node.firstChild) node.removeChild(node.firstChild);
  }

  async function api(url, opts) {
    const o = Object.assign({ credentials: "same-origin" }, opts || {});
    const headers = Object.assign({ "X-Requested-With": "OTIC-Web" }, o.headers || {});
    if (o.json !== undefined) {
      headers["Content-Type"] = "application/json";
      o.body = JSON.stringify(o.json);
      delete o.json;
    }
    o.headers = headers;
    const res = await fetch(url, o);
    let data = null;
    const ct = res.headers.get("Content-Type") || "";
    if (ct.includes("application/json")) {
      data = await res.json();
    }
    if (!res.ok) {
      const msg = (data && data.message) || `Error HTTP ${res.status}`;
      const err = new Error(msg);
      err.status = res.status;
      err.data = data;
      throw err;
    }
    return data;
  }

  function fmtDateTime(val) {
    if (!val) return "-";
    const d = new Date(val);
    if (Number.isNaN(d.getTime())) return "-";
    return d.toLocaleString("es-VE", { dateStyle: "short", timeStyle: "short" });
  }

  function fmtDate(val) {
    if (!val) return "-";
    const d = new Date(val);
    if (Number.isNaN(d.getTime())) return "-";
    return d.toLocaleDateString("es-VE");
  }

  let toastTimer = null;
  function toast(msg, kind) {
    let t = document.getElementById("toast");
    if (!t) {
      t = el("div", { id: "toast", class: "toast" });
      document.body.appendChild(t);
    }
    t.textContent = msg;
    t.className = "toast show " + (kind === "err" ? "err" : "ok");
    if (toastTimer) clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { t.className = "toast"; }, 3600);
  }

  function checkPasswordRules(pw, minLen, strictSymbols) {
    const allowedSpecial = strictSymbols ? /^[A-Za-z0-9.*/\-+]+$/ : /^[^\x00-\x1f\x7f]+$/;
    const hasSpecial = strictSymbols ? /[.*/\-+]/.test(pw) : /[!"#$%&'()*+,\-./:;<=>?@[\\\]^_`{|}~]/.test(pw);
    return {
      len: pw.length >= minLen,
      upper: /[A-Z]/.test(pw),
      lower: /[a-z]/.test(pw),
      digit: /[0-9]/.test(pw),
      special: hasSpecial,
      charset: pw.length === 0 || allowedSpecial.test(pw)
    };
  }

  function makeEyeIcon(isVisible) {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("fill", "none");
    svg.setAttribute("stroke", "currentColor");
    svg.setAttribute("stroke-width", "2");
    svg.setAttribute("stroke-linecap", "round");
    svg.setAttribute("stroke-linejoin", "round");
    const p1 = document.createElementNS("http://www.w3.org/2000/svg", "path");
    p1.setAttribute("d", isVisible
      ? "M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19m-6.72-1.07a3 3 0 1 1-4.24-4.24"
      : "M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z");
    svg.appendChild(p1);
    if (isVisible) {
      const line = document.createElementNS("http://www.w3.org/2000/svg", "line");
      line.setAttribute("x1", "1"); line.setAttribute("y1", "1");
      line.setAttribute("x2", "23"); line.setAttribute("y2", "23");
      svg.appendChild(line);
    } else {
      const c = document.createElementNS("http://www.w3.org/2000/svg", "circle");
      c.setAttribute("cx", "12"); c.setAttribute("cy", "12"); c.setAttribute("r", "3");
      svg.appendChild(c);
    }
    return svg;
  }

  // Envuelve automáticamente todo input[type="password"] con un botón ojito accesible
  function initPasswordToggles() {
    document.querySelectorAll('input[type="password"]').forEach((input) => {
      if (input.dataset.eyeAttached === "1") return;
      input.dataset.eyeAttached = "1";
      const wrap = document.createElement("div");
      wrap.className = "pw-wrap";
      input.parentNode.insertBefore(wrap, input);
      wrap.appendChild(input);

      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "pw-eye-btn";
      btn.title = "Mostrar contraseña";
      btn.setAttribute("aria-label", "Mostrar contraseña");
      btn.appendChild(makeEyeIcon(false));

      btn.addEventListener("click", () => {
        const show = input.type === "password";
        input.type = show ? "text" : "password";
        btn.title = show ? "Ocultar contraseña" : "Mostrar contraseña";
        btn.setAttribute("aria-label", btn.title);
        clear(btn);
        btn.appendChild(makeEyeIcon(show));
      });
      wrap.appendChild(btn);
    });
  }

  document.addEventListener("DOMContentLoaded", initPasswordToggles);

  return { el, clear, api, fmtDateTime, fmtDate, toast, checkPasswordRules, initPasswordToggles };
})();
