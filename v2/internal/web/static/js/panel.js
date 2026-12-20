(function () {
  const { el, clear, api, fmtDateTime, fmtDate, toast } = window.OTIC;

  const state = {
    me: null,
    page: 1,
    totalPages: 1,
    limit: 15,
    period: "mensual",
    resolveTicketId: null,
    editActId: null,
    editUserId: null,
    reportType: "mensual",
    techOptions: []
  };

  function openModal(id) { document.getElementById(id).classList.add("open"); }
  function closeModal(id) { document.getElementById(id).classList.remove("open"); }

  document.querySelectorAll("[data-close]").forEach((btn) => {
    btn.addEventListener("click", () => closeModal(btn.dataset.close));
  });

  // Sidebar colapsable
  document.getElementById("hamburgerBtn").addEventListener("click", () => {
    const sb = document.getElementById("sidebar");
    const mc = document.getElementById("mainContent");
    if (window.innerWidth <= 900) {
      sb.classList.toggle("mobile-open");
    } else {
      sb.classList.toggle("collapsed");
      mc.classList.toggle("expanded");
    }
  });

  // Navegación entre vistas
  function switchView(name) {
    document.querySelectorAll(".view-section").forEach((v) => v.classList.remove("active"));
    document.querySelectorAll(".nav-btn[data-view]").forEach((b) => b.classList.remove("active"));
    const target = document.getElementById("view-" + name);
    if (target) target.classList.add("active");
    const navBtn = document.querySelector(`.nav-btn[data-view="${name}"]`);
    if (navBtn) navBtn.classList.add("active");
    if (window.innerWidth <= 900) document.getElementById("sidebar").classList.remove("mobile-open");

    if (name === "tickets") loadTickets();
    else if (name === "bitacora") loadBitacora();
    else if (name === "metrics") loadMetrics();
    else if (name === "users") loadUsers();
    else if (name === "sessions") loadSessions();
    else if (name === "audit") loadAudit();
  }

  document.querySelectorAll(".nav-btn[data-view]").forEach((btn) => {
    btn.addEventListener("click", () => switchView(btn.dataset.view));
  });

  // Logout
  document.getElementById("logoutBtn").addEventListener("click", async () => {
    try { await api("/api/auth/logout", { method: "POST" }); } catch (_) {}
    window.location.href = "index.html";
  });

  // ================= TICKETS =================
  async function loadTickets() {
    const qs = new URLSearchParams({ page: String(state.page), limit: String(state.limit) });
    const d = document.getElementById("fDesde").value;
    const h = document.getElementById("fHasta").value;
    const s = document.getElementById("fStatus").value;
    const c = document.getElementById("fCategoria").value;
    const q = document.getElementById("fBuscar").value.trim();
    if (d) qs.set("fechaInicio", d);
    if (h) qs.set("fechaFin", h);
    if (s) qs.set("status", s);
    if (c) qs.set("categoria", c);
    if (q) qs.set("q", q);

    try {
      const data = await api("/api/tickets/list?" + qs.toString());
      state.totalPages = data.totalPages || 1;
      const tbody = document.getElementById("ticketsTbody");
      clear(tbody);

      if (!data.tickets || data.tickets.length === 0) {
        tbody.appendChild(el("tr", null, el("td", { colspan: "10", style: "text-align:center;color:#a6bdd6;", text: "Sin tickets para los filtros seleccionados." })));
      } else {
        for (const t of data.tickets) {
          const badgeCls = t.status === "Resuelto" ? "badge-done" : (t.status === "En proceso" ? "badge-progress" : "badge-open");
          const actions = [];

          actions.push(el("button", {
            class: "btn btn-success btn-sm",
            text: t.status === "Resuelto" ? "Ver/Editar" : "Atender",
            onclick: () => openResolveModal(t)
          }));

          if (t.tiene_adjunto) {
            actions.push(el("button", {
              class: "btn btn-info btn-sm",
              text: "Foto",
              onclick: () => {
                document.getElementById("imgModalTitle").textContent = "Captura — Ticket #" + t.id_ticket;
                document.getElementById("imgModalEl").src = `/api/tickets/${t.id_ticket}/adjunto?ts=${Date.now()}`;
                openModal("imgModal");
              }
            }));
          }

          actions.push(el("button", {
            class: "btn btn-warning btn-sm",
            text: t.telegram_vinculado ? "Chat TG ✓" : "Mensajes",
            onclick: () => openMessagesModal(t)
          }));

          const tr = el("tr", null, [
            el("td", { text: "#" + t.id_ticket }),
            el("td", { text: fmtDateTime(t.fecha_creacion) }),
            el("td", null, [
              el("div", { style: "font-weight:600;", text: t.nombre }),
              el("div", { style: "font-size:11px;color:#a6bdd6;", text: t.cargo || "-" })
            ]),
            el("td", null, [
              el("div", { text: t.centro }),
              el("div", { style: "font-size:11px;color:#a6bdd6;", text: t.oficina || "-" })
            ]),
            el("td", { text: t.categoria }),
            el("td", { style: "max-width:220px;white-space:pre-wrap;", text: t.falla }),
            el("td", null, el("span", { class: "badge " + badgeCls, text: t.status })),
            el("td", { text: t.atendido_por || "-" }),
            el("td", { style: "max-width:200px;white-space:pre-wrap;", text: t.solucion || "-" }),
            el("td", null, el("div", { style: "display:flex;gap:4px;flex-wrap:wrap;" }, actions))
          ]);
          tbody.appendChild(tr);
        }
      }

      document.getElementById("pageInfo").textContent = `Página ${state.page} de ${state.totalPages} (${data.totalTickets || 0} tickets)`;
      document.getElementById("prevPageBtn").disabled = state.page <= 1;
      document.getElementById("nextPageBtn").disabled = state.page >= state.totalPages;
    } catch (err) {
      if (err.status === 401 || err.status === 403) { window.location.href = "login.html"; return; }
      toast(err.message, "err");
    }
  }

  document.getElementById("btnRefreshTickets").addEventListener("click", loadTickets);
  document.getElementById("btnApplyFilter").addEventListener("click", () => { state.page = 1; loadTickets(); });
  document.getElementById("btnClearFilter").addEventListener("click", () => {
    ["fDesde", "fHasta", "fStatus", "fCategoria", "fBuscar"].forEach((id) => { document.getElementById(id).value = ""; });
    state.page = 1;
    loadTickets();
  });
  document.getElementById("prevPageBtn").addEventListener("click", () => { if (state.page > 1) { state.page--; loadTickets(); } });
  document.getElementById("nextPageBtn").addEventListener("click", () => { if (state.page < state.totalPages) { state.page++; loadTickets(); } });

  function openResolveModal(ticket) {
    state.resolveTicketId = ticket.id_ticket;
    document.getElementById("resolveModalTitle").textContent = `Ticket #${ticket.id_ticket} — ${ticket.nombre}`;
    document.getElementById("resStatus").value = ticket.status;
    document.getElementById("resSolucion").value = ticket.solucion || "";

    const wrap = document.getElementById("resAssignWrap");
    if (state.me.rol === "admin") {
      wrap.classList.remove("hidden");
      const sel = document.getElementById("resAssignTo");
      clear(sel);
      sel.appendChild(el("option", { value: "", text: "(Mantener / Yo mismo)" }));
      for (const op of state.techOptions) {
        const opt = el("option", { value: String(op.id), text: `${op.nombre} (${op.rol})` });
        if (ticket.atendido_por_id === op.id) opt.selected = true;
        sel.appendChild(opt);
      }
    } else {
      wrap.classList.add("hidden");
    }
    openModal("resolveModal");
  }

  document.getElementById("btnSaveResolve").addEventListener("click", async () => {
    const status = document.getElementById("resStatus").value;
    const solucion = document.getElementById("resSolucion").value.trim();
    if (status === "Resuelto" && !solucion) {
      toast("Debes escribir la solución aplicada.", "err");
      return;
    }
    const payload = { status, solucion };
    if (state.me.rol === "admin") {
      const aid = parseInt(document.getElementById("resAssignTo").value, 10);
      if (!Number.isNaN(aid) && aid > 0) payload.atendido_por_id = aid;
    }
    try {
      await api(`/api/tickets/${state.resolveTicketId}/resolve`, { method: "PUT", json: payload });
      closeModal("resolveModal");
      toast("Ticket actualizado correctamente.", "ok");
      loadTickets();
    } catch (err) {
      toast(err.message, "err");
    }
  });

  async function openMessagesModal(ticket) {
    document.getElementById("msgModalTitle").textContent = `Historial Telegram — Ticket #${ticket.id_ticket}`;
    const list = document.getElementById("msgList");
    clear(list);
    const topicLink = document.getElementById("msgTopicLink");
    if (ticket.telegram_topic_url) {
      topicLink.href = ticket.telegram_topic_url;
      topicLink.classList.remove("hidden");
    } else {
      topicLink.classList.add("hidden");
    }
    openModal("msgModal");

    try {
      const data = await api(`/api/tickets/${ticket.id_ticket}/mensajes`);
      if (!data.mensajes || data.mensajes.length === 0) {
        list.appendChild(el("div", { class: "msg-bubble sistema", text: "Aún no hay mensajes registrados en Telegram para este ticket." }));
        return;
      }
      for (const m of data.mensajes) {
        list.appendChild(el("div", { class: "msg-bubble " + m.origen }, [
          el("div", { class: "msg-meta", text: `${m.autor_nombre} · ${fmtDateTime(m.creado_en)}` }),
          el("div", { style: "white-space:pre-wrap;", text: m.mensaje })
        ]));
      }
    } catch (err) {
      list.appendChild(el("div", { class: "msg-bubble sistema", text: err.message }));
    }
  }

  // Ticket rápido manual
  document.getElementById("btnOpenManual").addEventListener("click", () => {
    ["mNombre", "mOficina", "mCargo", "mFalla", "mSolucion"].forEach((id) => { document.getElementById(id).value = ""; });
    document.getElementById("mCentro").selectedIndex = 0;
    document.getElementById("mStatus").value = "Resuelto";
    openModal("manualModal");
  });

  document.getElementById("btnSaveManual").addEventListener("click", async () => {
    const payload = {
      nombre: document.getElementById("mNombre").value.trim(),
      oficina: document.getElementById("mOficina").value.trim(),
      centro: document.getElementById("mCentro").value.trim(),
      cargo: document.getElementById("mCargo").value.trim(),
      categoria: document.getElementById("mCategoria").value,
      status: document.getElementById("mStatus").value,
      falla: document.getElementById("mFalla").value.trim(),
      solucion: document.getElementById("mSolucion").value.trim()
    };
    if (!payload.nombre || !payload.falla) {
      toast("Nombre y falla son obligatorios.", "err");
      return;
    }
    try {
      await api("/api/tickets/create-manual", { method: "POST", json: payload });
      closeModal("manualModal");
      toast("Ticket rápido registrado.", "ok");
      state.page = 1;
      loadTickets();
    } catch (err) {
      toast(err.message, "err");
    }
  });

  // ================= BITÁCORA =================
  async function loadBitacora() {
    try {
      const data = await api("/api/bitacora");
      const tbody = document.getElementById("bitacoraTbody");
      clear(tbody);
      if (!data || data.length === 0) {
        tbody.appendChild(el("tr", null, el("td", { colspan: "5", style: "text-align:center;color:#a6bdd6;", text: "No hay actividades registradas aún." })));
        return;
      }
      for (const act of data) {
        const isOwner = act.usuario_id && act.usuario_id === state.me.id;
        const actionNode = isOwner
          ? el("button", { class: "btn btn-warning btn-sm", text: "Editar", onclick: () => openActModal(act) })
          : el("span", { style: "color:#a6bdd6;font-size:11px;font-style:italic;", text: "Solo lectura" });
        tbody.appendChild(el("tr", null, [
          el("td", { text: fmtDate(act.fecha_actividad) }),
          el("td", { style: "font-weight:600;", text: act.titulo_actividad }),
          el("td", null, [
            el("div", { style: "white-space:pre-wrap;", text: act.descripcion }),
            act.recomendaciones_estrategicas ? el("div", { style: "font-size:11px;color:#9df0b2;margin-top:4px;white-space:pre-wrap;", text: "Impacto: " + act.recomendaciones_estrategicas }) : null
          ]),
          el("td", { text: act.tecnico }),
          el("td", null, actionNode)
        ]));
      }
    } catch (err) {
      toast(err.message, "err");
    }
  }

  function openActModal(act) {
    state.editActId = act ? act.id : null;
    document.getElementById("actModalTitle").textContent = act ? "Editar Actividad" : "Registrar Proyecto OTIC";
    document.getElementById("actTitulo").value = act ? act.titulo_actividad : "";
    document.getElementById("actAccion").value = act ? act.descripcion : "";
    document.getElementById("actImpacto").value = act ? (act.recomendaciones_estrategicas || "") : "";
    openModal("actModal");
  }

  document.getElementById("btnNewAct").addEventListener("click", () => openActModal(null));
  document.getElementById("btnSaveAct").addEventListener("click", async () => {
    const payload = {
      titulo: document.getElementById("actTitulo").value.trim(),
      accion: document.getElementById("actAccion").value.trim(),
      impacto: document.getElementById("actImpacto").value.trim()
    };
    if (!payload.titulo || !payload.accion) {
      toast("Título y acción son obligatorios.", "err");
      return;
    }
    try {
      if (state.editActId) {
        await api(`/api/bitacora/${state.editActId}`, { method: "PUT", json: payload });
        toast("Actividad actualizada.", "ok");
      } else {
        await api("/api/bitacora", { method: "POST", json: payload });
        toast("Actividad registrada.", "ok");
      }
      closeModal("actModal");
      loadBitacora();
    } catch (err) {
      toast(err.message, "err");
    }
  });

  // ================= MÉTRICAS CON DONAS SVG INTERACTIVAS (ADMIN) =================
  const DONUT_COLORS = [
    "#1e90ff", "#28a745", "#ffc107", "#dc3545", "#9b59b6",
    "#17a2b8", "#fd7e14", "#20c997", "#e83e8c", "#6ea8fe",
    "#adb5bd", "#f39c12"
  ];
  const tooltipEl = document.getElementById("chartTooltip");

  function moveTooltip(e, title, val, pct) {
    if (!tooltipEl) return;
    clear(tooltipEl);
    tooltipEl.appendChild(el("div", { style: "font-weight:700;color:#1e90ff;", text: title }));
    tooltipEl.appendChild(el("div", { text: `${val} ticket(s) · ${pct}%` }));
    tooltipEl.style.left = Math.min(window.innerWidth - 220, e.clientX + 14) + "px";
    tooltipEl.style.top = Math.min(window.innerHeight - 80, e.clientY + 14) + "px";
    tooltipEl.style.display = "block";
  }

  function hideTooltip() {
    if (tooltipEl) tooltipEl.style.display = "none";
  }

  function svgEl(tag, attrs) {
    const n = document.createElementNS("http://www.w3.org/2000/svg", tag);
    for (const [k, v] of Object.entries(attrs || {})) n.setAttribute(k, String(v));
    return n;
  }

  function periodDateRange(periodo) {
    const now = new Date();
    const fmt = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
    if (periodo === "diario") return { fechaInicio: fmt(now), fechaFin: fmt(now) };
    if (periodo === "semanal") {
      const s = new Date(now.getTime() - 6 * 86400000);
      return { fechaInicio: fmt(s), fechaFin: fmt(now) };
    }
    if (periodo === "anual") return { fechaInicio: `${now.getFullYear()}-01-01`, fechaFin: fmt(now) };
    const mStart = new Date(now.getFullYear(), now.getMonth(), 1);
    return { fechaInicio: fmt(mStart), fechaFin: fmt(now) };
  }

  async function showDrilldown(title, filterParams) {
    const box = document.getElementById("drilldownBox");
    const tbody = document.getElementById("drilldownTbody");
    document.getElementById("drilldownTitle").textContent = title;
    clear(tbody);
    tbody.appendChild(el("tr", null, el("td", { colspan: "8", style: "color:#a6bdd6;", text: "Cargando tickets..." })));
    box.classList.remove("hidden");

    const range = periodDateRange(state.period);
    const qs = new URLSearchParams(Object.assign({ limit: "50", page: "1" }, range, filterParams || {}));
    try {
      const data = await api("/api/tickets/list?" + qs.toString());
      clear(tbody);
      if (!data.tickets || data.tickets.length === 0) {
        tbody.appendChild(el("tr", null, el("td", { colspan: "8", style: "color:#a6bdd6;", text: "Sin tickets para esta selección en el periodo actual." })));
        return;
      }
      for (const t of data.tickets) {
        const bCls = t.status === "Resuelto" ? "badge-done" : (t.status === "En proceso" ? "badge-progress" : "badge-open");
        tbody.appendChild(el("tr", null, [
          el("td", { text: "#" + t.id_ticket }),
          el("td", { text: fmtDateTime(t.fecha_creacion) }),
          el("td", { text: t.nombre }),
          el("td", { text: t.centro }),
          el("td", { text: t.categoria }),
          el("td", null, el("span", { class: "badge " + bCls, text: t.status })),
          el("td", { text: t.atendido_por || "-" }),
          el("td", { style: "max-width:220px;white-space:pre-wrap;", text: t.falla })
        ]));
      }
      box.scrollIntoView({ behavior: "smooth", block: "nearest" });
    } catch (err) {
      clear(tbody);
      tbody.appendChild(el("tr", null, el("td", { colspan: "8", style: "color:#ff6b6b;", text: err.message })));
    }
  }

  document.getElementById("btnCloseDrilldown").addEventListener("click", () => {
    document.getElementById("drilldownBox").classList.add("hidden");
  });

  function renderDonut(containerId, items, opts) {
    const box = document.getElementById(containerId);
    clear(box);
    const total = items.reduce((acc, it) => acc + it.total, 0);
    const r = 62;
    const cx = 88, cy = 88;
    const circ = 2 * Math.PI * r;

    const svg = svgEl("svg", { viewBox: "0 0 176 176", class: "donut-svg" });
    svg.appendChild(svgEl("circle", { cx, cy, r, fill: "none", stroke: "rgba(255,255,255,0.08)", "stroke-width": "22" }));

    const centerVal = svgEl("text", { x: cx, y: cy - 3, "text-anchor": "middle", fill: "#fff", "font-size": "24", "font-weight": "700" });
    centerVal.textContent = String(total);
    const centerLbl = svgEl("text", { x: cx, y: cy + 16, "text-anchor": "middle", fill: "#a6bdd6", "font-size": "11" });
    centerLbl.textContent = (opts && opts.centerLabel) || "Total";

    const segMap = [];
    let offset = 0;
    const legend = el("div", { class: "donut-legend" });

    items.forEach((it, idx) => {
      const color = it.color || DONUT_COLORS[idx % DONUT_COLORS.length];
      const pct = total > 0 ? Math.round((it.total / total) * 100) : 0;
      let seg = null;

      if (total > 0 && it.total > 0) {
        const dash = (it.total / total) * circ;
        seg = svgEl("circle", {
          cx, cy, r,
          fill: "none",
          stroke: color,
          "stroke-width": "22",
          "stroke-dasharray": `${dash} ${circ - dash}`,
          "stroke-dashoffset": -offset,
          transform: `rotate(-90 ${cx} ${cy})`,
          class: "donut-seg"
        });
        offset += dash;
        svg.appendChild(seg);
        segMap.push({ seg, it, pct });
      }

      const legendItem = el("div", { class: "legend-item" }, [
        el("div", { class: "legend-left" }, [
          el("span", { class: "legend-dot", style: `background:${color};` }),
          el("span", { class: "legend-label", title: it.label, text: it.label })
        ]),
        el("strong", { text: `${it.total} (${pct}%)` })
      ]);

      const onEnter = (e) => {
        centerVal.textContent = String(it.total);
        centerLbl.textContent = it.shortLabel || (it.label.length > 14 ? it.label.slice(0, 13) + "…" : it.label);
        if (seg) seg.classList.add("active");
        legendItem.classList.add("active");
        if (e && e.clientX !== undefined) moveTooltip(e, it.label, it.total, pct);
      };
      const onLeave = () => {
        centerVal.textContent = String(total);
        centerLbl.textContent = (opts && opts.centerLabel) || "Total";
        if (seg) seg.classList.remove("active");
        legendItem.classList.remove("active");
        hideTooltip();
      };
      const onClick = () => {
        if (opts && typeof opts.onSelect === "function") opts.onSelect(it);
      };

      if (seg) {
        seg.addEventListener("mouseenter", onEnter);
        seg.addEventListener("mousemove", onEnter);
        seg.addEventListener("mouseleave", onLeave);
        seg.addEventListener("click", onClick);
      }
      legendItem.addEventListener("mouseenter", onEnter);
      legendItem.addEventListener("mouseleave", onLeave);
      legendItem.addEventListener("click", onClick);
      legend.appendChild(legendItem);
    });

    svg.appendChild(centerVal);
    svg.appendChild(centerLbl);

    const wrap = el("div", { class: "donut-wrap" }, [svg, legend]);
    box.appendChild(wrap);
  }

  document.querySelectorAll("[data-period]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.period = btn.dataset.period;
      document.querySelectorAll("[data-period]").forEach((b) => {
        b.className = b.dataset.period === state.period ? "btn btn-primary btn-sm" : "btn btn-ghost btn-sm";
      });
      document.getElementById("drilldownBox").classList.add("hidden");
      loadMetrics();
    });
  });

  function renderBars(containerId, items, fillClass) {
    const box = document.getElementById(containerId);
    clear(box);
    if (!items || items.length === 0) {
      box.appendChild(el("div", { class: "hint", text: "Sin datos en este período." }));
      return;
    }
    const max = Math.max(1, ...items.map((x) => x.total));
    const list = el("div", { class: "rank-list" });
    items.forEach((it, idx) => {
      const pct = Math.round((it.total / max) * 100);
      list.appendChild(el("div", { class: "rank-item" }, [
        el("div", { class: "rank-pos", text: "#" + (idx + 1) }),
        el("div", { class: "rank-body" }, [
          el("div", { class: "rank-name", title: it.label, text: it.label }),
          el("div", { class: "bar-track" }, el("div", { class: "bar-fill " + (fillClass || ""), style: `width:${pct}%` }))
        ]),
        el("div", { class: "rank-pill " + (fillClass === "warn" ? "warn" : ""), text: String(it.total) })
      ]));
    });
    box.appendChild(list);
  }

  function drawTrend(points) {
    const box = document.getElementById("trendChart");
    clear(box);
    if (!points || points.length === 0) {
      box.appendChild(el("div", { class: "hint", text: "Sin datos en los últimos 14 días." }));
      return;
    }
    const maxVal = Math.max(1, ...points.flatMap((p) => [p.creados, p.resueltos]));

    const legend = el("div", { class: "trend-legend-top" }, [
      el("span", { class: "trend-legend-item" }, [
        el("span", { class: "legend-dot", style: "background:#1e90ff;border-radius:3px;" }),
        document.createTextNode("Creados")
      ]),
      el("span", { class: "trend-legend-item" }, [
        el("span", { class: "legend-dot", style: "background:#28a745;border-radius:3px;" }),
        document.createTextNode("Resueltos")
      ])
    ]);

    const grid = el("div", { class: "trend-grid" });
    const labels = el("div", { class: "trend-labels" });

    for (const p of points) {
      const pctC = p.creados > 0 ? Math.max(8, Math.round((p.creados / maxVal) * 100)) : 0;
      const pctR = p.resueltos > 0 ? Math.max(8, Math.round((p.resueltos / maxVal) * 100)) : 0;
      const col = el("div", { class: "trend-col" }, el("div", { class: "trend-bars" }, [
        el("div", { class: "trend-bar creados", style: `height:${pctC}%;${p.creados === 0 ? "opacity:0;" : ""}` }),
        el("div", { class: "trend-bar resueltos", style: `height:${pctR}%;${p.resueltos === 0 ? "opacity:0;" : ""}` })
      ]));
      const onMove = (e) => {
        if (!tooltipEl) return;
        clear(tooltipEl);
        tooltipEl.appendChild(el("div", { style: "font-weight:700;color:#1e90ff;", text: "Día " + p.dia }));
        tooltipEl.appendChild(el("div", { text: `Creados: ${p.creados} · Resueltos: ${p.resueltos}` }));
        tooltipEl.style.left = Math.min(window.innerWidth - 220, e.clientX + 14) + "px";
        tooltipEl.style.top = Math.min(window.innerHeight - 80, e.clientY + 14) + "px";
        tooltipEl.style.display = "block";
      };
      col.addEventListener("mouseenter", onMove);
      col.addEventListener("mousemove", onMove);
      col.addEventListener("mouseleave", hideTooltip);
      grid.appendChild(col);
      labels.appendChild(el("div", { text: p.dia }));
    }

    box.appendChild(legend);
    box.appendChild(grid);
    box.appendChild(labels);
  }

  async function loadMetrics() {
    try {
      const data = await api(`/api/admin/metrics?periodo=${encodeURIComponent(state.period)}`);
      const r = data.resumen;
      const kpi = document.getElementById("kpiGrid");
      clear(kpi);
      const cards = [
        ["Tickets Creados", r.creados],
        ["Por Atender", r.por_atender],
        ["En Proceso", r.en_proceso],
        ["Resueltos", r.resueltos],
        ["Tiempo Medio (min)", Math.round(r.promedio_resolucion_min)]
      ];
      for (const [lbl, val] of cards) {
        kpi.appendChild(el("div", { class: "kpi-card" }, [
          el("div", { class: "kpi-val", text: String(val) }),
          el("div", { class: "kpi-lbl", text: lbl })
        ]));
      }

      renderDonut("donutStatus", [
        { label: "Por Atender", total: r.por_atender, color: "#dc3545", key: "Por Atender" },
        { label: "En proceso", total: r.en_proceso, color: "#ffc107", key: "En proceso" },
        { label: "Resueltos", total: r.resueltos, color: "#28a745", key: "Resuelto" }
      ], {
        centerLabel: state.period.toUpperCase(),
        onSelect: (it) => showDrilldown(`Tickets en estado: ${it.label} (${state.period})`, { status: it.key })
      });

      renderDonut("donutTech", (data.ranking_tecnicos || []).map((t) => ({
        label: t.nombre,
        total: t.resueltos,
        id: t.id
      })), {
        centerLabel: "Resueltos",
        onSelect: (it) => showDrilldown(`Tickets atendidos por: ${it.label} (${state.period})`, { atendido_por_id: String(it.id) })
      });

      renderDonut("donutCenters", (data.centros_oficiales || []).map((c) => ({
        label: c.label,
        total: c.total
      })), {
        centerLabel: "Por Centro",
        onSelect: (it) => showDrilldown(`Tickets del centro/dpto: ${it.label} (${state.period})`, { centro: it.label })
      });

      renderDonut("donutCats", (data.por_categoria || []).map((c) => ({
        label: c.label,
        total: c.total
      })), {
        centerLabel: "Categorías",
        onSelect: (it) => showDrilldown(`Tickets de categoría: ${it.label} (${state.period})`, { categoria: it.label })
      });

      renderBars("topOficina", data.reincidencia_oficina, "warn");
      renderBars("topUsuario", data.reincidencia_usuario, "");
      drawTrend(data.tendencia_14d || []);
    } catch (err) {
      toast(err.message, "err");
    }
  }

  // ================= USUARIOS / GESTIÓN DE TÉCNICOS (ADMIN) =================
  async function loadUsers() {
    try {
      const data = await api("/api/admin/users");
      const users = data.usuarios || [];
      const uKpi = document.getElementById("usersKpiGrid");
      clear(uKpi);
      const activeCnt = users.filter((u) => u.activo).length;
      const onlineCnt = users.filter((u) => u.en_linea).length;
      const tgCnt = users.filter((u) => u.telegram_user_id).length;
      const pendingPw = users.filter((u) => u.debe_cambiar_clave).length;
      for (const [lbl, val] of [
        ["Cuentas Activas", activeCnt],
        ["En Línea Ahora", onlineCnt],
        ["Con Telegram Vinculado", tgCnt],
        ["Pendientes Cambio de Clave", pendingPw]
      ]) {
        uKpi.appendChild(el("div", { class: "kpi-card" }, [
          el("div", { class: "kpi-val", text: String(val) }),
          el("div", { class: "kpi-lbl", text: lbl })
        ]));
      }

      const tbody = document.getElementById("usersTbody");
      clear(tbody);
      for (const u of users) {
        const statusBadge = u.activo
          ? el("span", { class: "badge badge-done", text: u.debe_cambiar_clave ? "Activo (clave temp.)" : "Activo" })
          : el("span", { class: "badge badge-paused", text: "Pausado" });
        const onlineBadge = u.en_linea
          ? el("span", { class: "badge badge-online", text: "En línea" })
          : el("span", { class: "badge badge-offline", text: "Desconectado" });

        const btns = [
          el("button", { class: "btn btn-primary btn-sm", text: "Editar", onclick: () => openUserModal(u) }),
          el("button", { class: "btn btn-warning btn-sm", text: "Reset Clave", onclick: () => resetPassword(u) })
        ];
        if (u.id !== state.me.id) {
          btns.push(el("button", {
            class: u.activo ? "btn btn-secondary btn-sm" : "btn btn-success btn-sm",
            text: u.activo ? "Pausar" : "Activar",
            onclick: () => toggleUserActive(u)
          }));
          btns.push(el("button", {
            class: "btn btn-danger btn-sm",
            text: "Eliminar",
            onclick: () => deleteUser(u)
          }));
        }

        tbody.appendChild(el("tr", null, [
          el("td", { style: "font-weight:600;", text: u.usuario }),
          el("td", { text: u.nombre_completo }),
          el("td", { text: u.rol === "admin" ? "Administrador Mayor" : "Técnico" }),
          el("td", null, statusBadge),
          el("td", null, onlineBadge),
          el("td", { text: u.telegram_user_id ? String(u.telegram_user_id) : "Sin vincular" }),
          el("td", { text: String(u.total_resueltos) }),
          el("td", { text: fmtDateTime(u.ultimo_login) }),
          el("td", null, el("div", { style: "display:flex;gap:4px;flex-wrap:wrap;" }, btns))
        ]));
      }
    } catch (err) {
      toast(err.message, "err");
    }
  }

  function openUserModal(user) {
    state.editUserId = user ? user.id : null;
    document.getElementById("userModalTitle").textContent = user ? "Editar Usuario" : "Nuevo Técnico / Administrador";
    document.getElementById("uUsuarioWrap").classList.toggle("hidden", Boolean(user));
    document.getElementById("uUsuario").value = user ? user.usuario : "";
    document.getElementById("uNombre").value = user ? user.nombre_completo : "";
    document.getElementById("uRol").value = user ? user.rol : "tecnico";
    document.getElementById("uTgId").value = user && user.telegram_user_id ? String(user.telegram_user_id) : "";
    openModal("userModal");
  }

  document.getElementById("btnNewUser").addEventListener("click", () => openUserModal(null));
  document.getElementById("btnSaveUser").addEventListener("click", async () => {
    const nombre = document.getElementById("uNombre").value.trim();
    const rol = document.getElementById("uRol").value;
    const tgRaw = document.getElementById("uTgId").value.trim();
    const tgVal = tgRaw ? parseInt(tgRaw, 10) : null;
    try {
      if (state.editUserId) {
        const body = { nombre_completo: nombre, rol };
        if (tgVal && tgVal > 0) body.telegram_user_id = tgVal;
        else body.clear_telegram = true;
        await api(`/api/admin/users/${state.editUserId}`, { method: "PUT", json: body });
        closeModal("userModal");
        toast("Usuario actualizado.", "ok");
      } else {
        const usuario = document.getElementById("uUsuario").value.trim().toLowerCase();
        const body = { usuario, nombre_completo: nombre, rol };
        if (tgVal && tgVal > 0) body.telegram_user_id = tgVal;
        const res = await api("/api/admin/users", { method: "POST", json: body });
        closeModal("userModal");
        showTempPassword(res.usuario, res.password_temporal);
      }
      loadUsers();
      loadTechOptions();
    } catch (err) {
      toast(err.message, "err");
    }
  });

  function showTempPassword(usuario, pass) {
    document.getElementById("tempPassUser").textContent = "Usuario: " + usuario;
    document.getElementById("tempPassValue").textContent = pass;
    openModal("tempPassModal");
  }

  document.getElementById("btnCopyTempPass").addEventListener("click", async () => {
    const val = document.getElementById("tempPassValue").textContent;
    try {
      await navigator.clipboard.writeText(val);
      toast("Clave temporal copiada.", "ok");
    } catch (_) {
      toast("Selecciona y copia la clave manualmente.", "err");
    }
  });

  async function resetPassword(u) {
    if (!confirm(`¿Resetear la clave de ${u.nombre_completo}? Se cerrarán sus sesiones activas.`)) return;
    try {
      const res = await api(`/api/admin/users/${u.id}/reset-password`, { method: "POST" });
      showTempPassword(u.usuario, res.password_temporal);
      loadUsers();
    } catch (err) {
      toast(err.message, "err");
    }
  }

  async function toggleUserActive(u) {
    const nextState = !u.activo;
    const msg = nextState ? `¿Reactivar acceso de ${u.nombre_completo}?` : `¿Pausar acceso de ${u.nombre_completo}? Se cerrarán sus sesiones activas.`;
    if (!confirm(msg)) return;
    try {
      await api(`/api/admin/users/${u.id}/status`, { method: "PATCH", json: { activo: nextState } });
      toast("Acceso actualizado.", "ok");
      loadUsers();
    } catch (err) {
      toast(err.message, "err");
    }
  }

  async function deleteUser(u) {
    if (!confirm(`¿Desactivar y remover a ${u.nombre_completo}? Se conservará su historial estadístico.`)) return;
    try {
      await api(`/api/admin/users/${u.id}`, { method: "DELETE" });
      toast("Usuario removido del equipo activo.", "ok");
      loadUsers();
      loadTechOptions();
    } catch (err) {
      toast(err.message, "err");
    }
  }

  // ================= SESIONES Y AUDITORÍA =================
  async function loadSessions() {
    try {
      const data = await api("/api/admin/sessions");
      const tbody = document.getElementById("sessionsTbody");
      clear(tbody);
      for (const s of data.sesiones || []) {
        tbody.appendChild(el("tr", null, [
          el("td", { style: "font-weight:600;", text: s.usuario }),
          el("td", { text: s.nombre_completo }),
          el("td", { text: s.rol === "admin" ? "Administrador" : "Técnico" }),
          el("td", { text: fmtDateTime(s.creada_en) }),
          el("td", { text: fmtDateTime(s.ultima_actividad) }),
          el("td", { text: fmtDateTime(s.expira_en) }),
          el("td", { text: s.ip || "-" })
        ]));
      }
    } catch (err) {
      toast(err.message, "err");
    }
  }
  document.getElementById("btnRefreshSessions").addEventListener("click", loadSessions);

  async function loadAudit() {
    try {
      const data = await api("/api/admin/audit");
      const tbody = document.getElementById("auditTbody");
      clear(tbody);
      for (const ev of data.eventos || []) {
        tbody.appendChild(el("tr", null, [
          el("td", { style: "white-space:nowrap;", text: fmtDateTime(ev.creado_en) }),
          el("td", { style: "font-weight:600;", text: ev.actor || "-" }),
          el("td", { style: "font-weight:600;color:#1e90ff;", text: ev.accion_label || "-" }),
          el("td", { text: ev.descripcion || "-" })
        ]));
      }
    } catch (err) {
      toast(err.message, "err");
    }
  }
  document.getElementById("btnRefreshAudit").addEventListener("click", loadAudit);

  // ================= INFORMES IMPRIMIBLES (SIN html2pdf.js NI XSS) =================
  function openReportConfig(tipo) {
    state.reportType = tipo;
    document.getElementById("reportModalTitle").textContent = tipo === "semanal"
      ? "Informe Semanal Ejecutivo (Admin)"
      : "Mi Informe Mensual";
    document.getElementById("reportRangeWrap").classList.toggle("hidden", tipo !== "semanal");
    document.getElementById("repRecom").value = "";
    if (tipo === "semanal") {
      const end = new Date();
      const start = new Date(Date.now() - 6 * 86400000);
      document.getElementById("repDesde").value = start.toISOString().slice(0, 10);
      document.getElementById("repHasta").value = end.toISOString().slice(0, 10);
    }
    openModal("reportModal");
  }
  document.getElementById("btnMyMonthly").addEventListener("click", () => openReportConfig("mensual"));
  document.getElementById("btnWeeklyReport").addEventListener("click", () => openReportConfig("semanal"));

  document.getElementById("btnPrintReport").addEventListener("click", async () => {
    try {
      let url = "/api/reports/mensual";
      if (state.reportType === "semanal") {
        const d = document.getElementById("repDesde").value;
        const h = document.getElementById("repHasta").value;
        const qs = new URLSearchParams();
        if (d) qs.set("desde", d);
        if (h) qs.set("hasta", h);
        url = "/api/reports/semanal?" + qs.toString();
      }
      const data = await api(url);
      buildPrintSheet(data, document.getElementById("repRecom").value.trim());
      closeModal("reportModal");
      setTimeout(() => window.print(), 150);
    } catch (err) {
      toast(err.message, "err");
    }
  });

  function buildPrintSheet(data, recom) {
    const sheet = document.getElementById("printSheet");
    clear(sheet);

    const isSem = data.tipo === "semanal";
    const title = isSem
      ? "INFORME SEMANAL DE INFRAESTRUCTURA, TELECOMUNICACIONES Y CIBERSEGURIDAD"
      : "INFORME MENSUAL DE GESTIÓN TÉCNICA";
    const sub = isSem
      ? `Periodo: ${data.fecha_inicio} al ${data.fecha_fin}`
      : `Especialista: ${data.tecnico} · Periodo: ${data.mes_texto}`;

    sheet.appendChild(el("div", { class: "print-header" }, [
      el("img", { src: "images/Logo-Negras.png", alt: "Logo OTIC" }),
      el("div", { style: "text-align:right;" }, [
        el("h2", { text: title }),
        el("div", { text: sub }),
        el("div", { text: "Dpto: OTIC (Oficina de Tecnologías de la Información y Comunicación)" })
      ])
    ]));

    if (isSem && data.resumen_grupo) {
      sheet.appendChild(el("h3", { text: "1. Resumen de Tickets Resueltos por Especialista" }));
      const ul = el("ul");
      for (const [k, v] of Object.entries(data.resumen_grupo)) {
        ul.appendChild(el("li", { text: `${k}: ${v} ticket(s) resuelto(s)` }));
      }
      if (!ul.firstChild) ul.appendChild(el("li", { text: "Sin tickets resueltos en el rango." }));
      sheet.appendChild(ul);
    }

    sheet.appendChild(el("h3", { text: `Proyectos y Operaciones en Bitácora (${(data.actividades || []).length})` }));
    if (!data.actividades || data.actividades.length === 0) {
      sheet.appendChild(el("p", { text: "Sin proyectos registrados en el periodo." }));
    } else {
      for (const a of data.actividades) {
        sheet.appendChild(el("div", { style: "margin-bottom:10px;" }, [
          el("strong", { text: `${a.fecha} — ${a.titulo}` }),
          el("div", { style: "white-space:pre-wrap;", text: "Acción: " + a.accion }),
          a.impacto ? el("div", { style: "white-space:pre-wrap;", text: "Impacto: " + a.impacto }) : null,
          a.tecnico ? el("div", { style: "font-style:italic;color:#444;", text: "Responsable: " + a.tecnico }) : null
        ]));
      }
    }

    sheet.appendChild(el("h3", { text: `Detalle de Tickets Resueltos (${(data.tickets || []).length})` }));
    if (data.tickets && data.tickets.length > 0) {
      const tbl = el("table");
      tbl.appendChild(el("thead", null, el("tr", null, [
        el("th", { text: "ID" }),
        el("th", { text: "Usuario / Centro" }),
        el("th", { text: "Categoría" }),
        el("th", { text: "Falla" }),
        el("th", { text: "Solución" }),
        isSem ? el("th", { text: "Técnico" }) : null
      ])));
      const tb = el("tbody");
      for (const t of data.tickets) {
        tb.appendChild(el("tr", null, [
          el("td", { text: "#" + t.id_ticket }),
          el("td", { text: `${t.nombre} (${t.centro}${t.oficina ? " - " + t.oficina : ""})` }),
          el("td", { text: t.categoria }),
          el("td", { text: t.falla }),
          el("td", { text: t.solucion || "-" }),
          isSem ? el("td", { text: t.atendido_por }) : null
        ]));
      }
      tbl.appendChild(tb);
      sheet.appendChild(tbl);
    } else {
      sheet.appendChild(el("p", { text: "No se resolvieron tickets en este periodo." }));
    }

    if (recom) {
      sheet.appendChild(el("h3", { text: "Recomendación Estratégica y Próximos Pasos" }));
      sheet.appendChild(el("p", { style: "white-space:pre-wrap;", text: recom }));
    }

    sheet.appendChild(el("p", {
      style: "margin-top:26px;text-align:right;border-top:1px solid #ccc;padding-top:8px;font-style:italic;color:#444;",
      text: "Generado por: " + (data.generado_por || state.me.nombre)
    }));
  }

  // ================= CAMBIAR MI CLAVE =================
  document.getElementById("btnChangeMyPw").addEventListener("click", () => {
    ["myCurPw", "myNewPw", "myConfPw"].forEach((id) => { document.getElementById(id).value = ""; });
    openModal("myPwModal");
  });
  document.getElementById("btnSaveMyPw").addEventListener("click", async () => {
    const actual = document.getElementById("myCurPw").value;
    const nueva = document.getElementById("myNewPw").value;
    const conf = document.getElementById("myConfPw").value;
    if (nueva !== conf) { toast("Las contraseñas no coinciden.", "err"); return; }
    try {
      await api("/api/auth/cambiar-clave", { method: "POST", json: { password_actual: actual, password_nueva: nueva } });
      closeModal("myPwModal");
      toast("Contraseña actualizada.", "ok");
    } catch (err) {
      toast(err.message, "err");
    }
  });

  async function loadTechOptions() {
    try {
      const data = await api("/api/personal/opciones");
      state.techOptions = data.tecnicos || [];
    } catch (_) {}
  }

  // ================= SIMULACIÓN VISTA TÉCNICO Y ACCESOS RÁPIDOS (ADMIN) =================
  function enterTechPreview() {
    if (!state.me || state.me.rol !== "admin") return;
    document.getElementById("adminNavGroup").classList.add("hidden");
    document.getElementById("techPreviewBanner").classList.remove("hidden");
    const tag = document.getElementById("headerRoleTag");
    tag.textContent = "TÉCNICO OTIC (SIMULACIÓN)";
    tag.classList.remove("admin");
    switchView("tickets");
  }
  function exitTechPreview() {
    if (!state.me || state.me.rol !== "admin") return;
    document.getElementById("adminNavGroup").classList.remove("hidden");
    document.getElementById("techPreviewBanner").classList.add("hidden");
    const tag = document.getElementById("headerRoleTag");
    tag.textContent = "ADMINISTRADOR MAYOR";
    tag.classList.add("admin");
    switchView("metrics");
  }
  document.getElementById("btnSimTech").addEventListener("click", enterTechPreview);
  document.getElementById("btnExitSimTech").addEventListener("click", exitTechPreview);
  document.getElementById("qaTickets").addEventListener("click", () => switchView("tickets"));
  document.getElementById("qaUsers").addEventListener("click", () => switchView("users"));
  document.getElementById("qaSimTech").addEventListener("click", enterTechPreview);

  // ================= INICIO =================
  (async function init() {
    try {
      const me = await api("/api/auth/me");
      if (me.debe_cambiar_clave) {
        window.location.href = "login.html";
        return;
      }
      state.me = me;
      document.getElementById("headerUserName").textContent = me.nombre;
      const tag = document.getElementById("headerRoleTag");
      await loadTechOptions();
      if (me.rol === "admin") {
        tag.textContent = "ADMINISTRADOR MAYOR";
        tag.classList.add("admin");
        document.getElementById("adminNavGroup").classList.remove("hidden");
        // Vista principal ejecutiva para el Administrador Mayor
        switchView("metrics");
      } else {
        tag.textContent = "TÉCNICO OTIC";
        // Vista operativa limpia para los técnicos
        switchView("tickets");
      }
    } catch (_) {
      window.location.href = "login.html";
    }
  })();
})();
