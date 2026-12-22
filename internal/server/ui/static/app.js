// Small progressive enhancements; the page works without them.

// Copy link: the run URL, absolute.
document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-copy]");
  if (!b) return;
  navigator.clipboard.writeText(new URL(b.dataset.copy, location.href).href).then(() => {
    const t = b.textContent;
    b.textContent = "Copied";
    setTimeout(() => (b.textContent = t), 1200);
  });
});

// Sort a result table by clicking a header; numbers compare as numbers,
// NULL sorts last.
function sortBy(th) {
  const table = th.closest("table");
  const col = +th.dataset.col;
  const dir = th.getAttribute("aria-sort") === "ascending" ? -1 : 1;
  table.querySelectorAll("th").forEach((h) => h.removeAttribute("aria-sort"));
  th.setAttribute("aria-sort", dir === 1 ? "ascending" : "descending");
  const body = table.tBodies[0];
  const key = (tr) => {
    const td = tr.cells[col];
    if (td.querySelector(".null")) return null;
    return td.textContent;
  };
  const numeric = th.closest("table").querySelector(`tbody td:nth-child(${col + 1})`)?.classList.contains("num");
  const rows = [...body.rows].sort((a, b) => {
    const x = key(a), y = key(b);
    if (x === null || y === null) return x === y ? 0 : x === null ? 1 : -1;
    if (numeric) return dir * (Number(x) - Number(y));
    return dir * x.localeCompare(y, undefined, { numeric: true });
  });
  body.append(...rows);
}
document.addEventListener("click", (e) => {
  const th = e.target.closest("th[data-col]");
  if (th) sortBy(th);
});
document.addEventListener("keydown", (e) => {
  const th = e.target.closest?.("th[data-col]");
  if (th && (e.key === "Enter" || e.key === " ")) { e.preventDefault(); sortBy(th); }
});

// Filter rows by text in any cell.
document.addEventListener("input", (e) => {
  if (!e.target.matches(".filter")) return;
  const needle = e.target.value.toLowerCase();
  const table = e.target.closest(".result, .panel").querySelector("tbody");
  for (const tr of table.rows) tr.hidden = needle !== "" && !tr.textContent.toLowerCase().includes(needle);
});

// Theme switch: Auto follows the OS; Light/Dark are remembered per browser.
function applyTheme(t) {
  if (t === "light" || t === "dark") document.documentElement.dataset.theme = t;
  else delete document.documentElement.dataset.theme;
  document.querySelectorAll("[data-theme-set]").forEach((b) =>
    b.setAttribute("aria-pressed", String(b.dataset.themeSet === (t || "auto"))));
  document.dispatchEvent(new Event("themechange"));
}
applyTheme(localStorage.getItem("theme"));
// changed in another tab
window.addEventListener("storage", (e) => { if (e.key === "theme") applyTheme(e.newValue); });
document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-theme-set]");
  if (!b) return;
  const t = b.dataset.themeSet;
  if (t === "auto") localStorage.removeItem("theme");
  else localStorage.setItem("theme", t);
  applyTheme(t);
});

// Back and forward: the desktop app has no browser toolbar.
document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-history]");
  if (b) history[b.dataset.history]();
});

// Copy a text (the draft as YAML, a result as Markdown).
document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-copy-text]");
  if (!b) return;
  navigator.clipboard.writeText(b.dataset.copyText).then(() => {
    const t = b.textContent;
    b.textContent = "Copied";
    setTimeout(() => (b.textContent = t), 1200);
  });
});

// Reset the draft editor to the saved statement.
document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-reset-sql]");
  if (!b) return;
  b.closest("form").querySelector("textarea[name=sql]").value = b.dataset.resetSql;
});

// A draft runs with the parameters currently in the form above, not only
// those of the last run.
document.addEventListener("submit", (e) => {
  const draft = e.target.closest(".draft-form");
  const params = document.querySelector("form.params");
  if (!draft || !params) return;
  if (e.submitter?.name) return; // to the builder: only the SQL counts
  draft.querySelectorAll("input[type=hidden]").forEach((i) => i.remove());
  for (const [k, v] of new FormData(params)) {
    const i = document.createElement("input");
    Object.assign(i, { type: "hidden", name: k, value: v });
    draft.append(i);
  }
});

// Sidebar search: matches queries of every project (title, id, description,
// project); other projects stay folded until something in them matches.
// "/" focuses the search.
(function () {
  const input = document.querySelector(".nav-search");
  if (!input) return;
  const sections = [...document.querySelectorAll(".nav-project")];
  const groups = [...document.querySelectorAll(".nav-group")];
  groups.forEach((g) => (g.dataset.wasOpen = g.open ? "1" : ""));
  const empty = document.querySelector(".nav-empty");
  input.addEventListener("input", () => {
    const words = input.value.toLowerCase().split(/\s+/).filter(Boolean);
    let any = false;
    for (const sec of sections) {
      let hits = 0;
      for (const li of sec.querySelectorAll("li")) {
        const ok = words.every((w) => li.dataset.search.includes(w));
        li.hidden = words.length > 0 && !ok;
        if (ok) hits++;
      }
      sec.classList.toggle("open", words.length > 0 && hits > 0);
      sec.hidden = words.length > 0 && hits === 0;
      any = any || hits > 0;
    }
    // folders: open those with hits while searching, hide the rest;
    // back to how they were when the search is cleared
    for (const g of groups) {
      const hit = g.querySelector(".nav-project:not([hidden])") !== null;
      g.hidden = words.length > 0 && !hit;
      g.open = words.length > 0 ? hit : g.dataset.wasOpen === "1";
    }
    empty.hidden = words.length === 0 || any;
  });
  input.addEventListener("keydown", (e) => {
    if (e.key === "Escape") { input.value = ""; input.dispatchEvent(new Event("input")); input.blur(); }
    if (e.key === "Enter") {
      const first = document.querySelector(".nav-project:not([hidden]) li:not([hidden]) a");
      if (first) location.href = first.href;
    }
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "/" && !e.target.closest("input, textarea, select")) { e.preventDefault(); input.focus(); }
  });
})();

// "refresh=1" fetches the results anew once; drop it from the address so a
// reload or a copied URL uses the cache again.
(function () {
  const u = new URL(location.href);
  if (!u.searchParams.has("refresh")) return;
  u.searchParams.delete("refresh");
  history.replaceState(null, "", u.pathname + (u.searchParams.size ? "?" + u.searchParams : "") + u.hash);
})();

// Stop a query that is still running; its placeholder then shows that.
document.addEventListener("click", async (e) => {
  const b = e.target.closest("[data-cancel]");
  if (!b) return;
  b.disabled = true;
  b.textContent = "Cancelling…";
  const r = await fetch(b.dataset.cancel, { method: "POST" });
  if (!r.ok) b.textContent = "Already done";
});

// Panels still running when the page was sent: fetch each once its query
// is done and put it in place. Deferred scripts (charts.js) have run by
// DOMContentLoaded, so new charts can be drawn right away.
document.addEventListener("DOMContentLoaded", () => {
  document.querySelectorAll("[data-load]").forEach(async (el) => {
    const card = el.closest(".panel, .query-result");
    try {
      let r;
      // 202: still running. The pause leaves connections free for other tabs.
      while ((r = await fetch(el.dataset.load)).status === 202) await new Promise((ok) => setTimeout(ok, 300));
      if (!r.ok) throw new Error(r.status === 404 ? "it is no longer available" : "HTTP " + r.status);
      const tpl = document.createElement("template");
      tpl.innerHTML = (await r.text()).trim();
      const fresh = tpl.content.firstElementChild;
      // keep what was opened or typed under SQL while waiting
      const sql = card.querySelector("details.sql"), edit = card.querySelector("details.edit");
      const focused = document.activeElement;
      if (sql?.open) fresh.querySelector("details.sql").open = true;
      if (edit) fresh.querySelector("details.edit")?.replaceWith(edit);
      card.replaceWith(fresh);
      if (edit?.contains(focused)) focused.focus({ preventScroll: true });
      if (window.runbookCharts) window.runbookCharts(fresh);
      const target = document.getElementById(location.hash.slice(1));
      if (target && fresh.contains(target)) target.scrollIntoView();
    } catch (e) {
      el.classList.remove("muted");
      el.classList.add("warn");
      el.textContent = `Could not load this result: ${e.message}. Reload the page.`;
    }
  });
});

// Query builder: the params follow the :binds of the SQL (the server reads
// them, it knows strings and comments), and only the fields the chosen
// chart uses are shown.
(function () {
  const form = document.querySelector(".builder");
  if (!form) return;
  const chart = form.elements.chart, sql = form.elements.sql;
  const params = form.querySelector(".b-params"), tpl = form.querySelector("template");
  const showChart = () => form.querySelectorAll("[data-charts]").forEach((f) =>
    (f.hidden = !f.dataset.charts.split(" ").includes(chart.value)));
  chart.addEventListener("change", showChart);
  showChart();

  const rows = () => [...params.querySelectorAll(".b-param")];
  const nameOf = (row) => row.querySelector("[name=p_name]").value.toLowerCase();
  const parked = new Map(); // rows whose bind is gone for now keep their settings
  let timer, asked = 0;
  async function sync() {
    const mine = ++asked;
    const r = await fetch("/binds", { method: "POST", body: new URLSearchParams({ sql: sql.value }) });
    if (!r.ok || mine !== asked) return;
    const names = await r.json();
    for (const row of rows()) if (!names.includes(nameOf(row))) { parked.set(nameOf(row), row); row.remove(); }
    const have = rows().map(nameOf);
    for (const n of names) {
      if (have.includes(n)) continue;
      let row = parked.get(n);
      parked.delete(n);
      if (!row) {
        row = tpl.content.firstElementChild.cloneNode(true);
        row.querySelector("[name=p_name]").value = n;
        row.querySelector(".b-name").textContent = ":" + n;
      }
      params.append(row);
    }
    form.querySelector(".b-noparams").hidden = names.length > 0;
  }
  sql.addEventListener("input", () => { clearTimeout(timer); timer = setTimeout(sync, 250); });
  form.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) { e.preventDefault(); form.querySelector("[value=preview]").click(); }
  });
  form.addEventListener("submit", (e) => { if (e.submitter) e.submitter.classList.add("busy"); });
})();

// Ask before a button marked data-confirm (deleting a page).
document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-confirm]");
  if (b && !confirm(b.dataset.confirm)) e.preventDefault();
});

// Layout editor: rows of panels, kept in the hidden "rows" field as lines
// of "id:width" words. The panels are drawn as wide as they will be.
(function () {
  const form = document.querySelector(".layout-editor");
  if (!form) return;
  const queries = JSON.parse(form.dataset.queries);
  const byId = new Map(queries.map((q) => [q.id, q]));
  const overview = form.dataset.overview === "true";
  const box = form.querySelector(".l-rows"), field = form.elements.rows;
  const key = "layout:" + form.dataset.key;
  const MAX = 6;
  let rows = field.value.split("\n").map((l) => l.split(/\s+/).filter(Boolean).map((w) => {
    const [id, width] = w.split(":");
    return { id, width: +width || 1 };
  })).filter((r) => r.length);
  if (overview) rows = [rows.flat()];

  // back from "+ New query": the unsaved state, with the new query added
  const add = new URLSearchParams(location.search).get("add");
  const saved = sessionStorage.getItem(key);
  if (add && saved) {
    const s = JSON.parse(saved);
    rows = s.rows;
    for (const [k, v] of Object.entries(s.fields)) if (form.elements[k]) form.elements[k].value = v;
  }
  sessionStorage.removeItem(key);
  if (add && byId.has(add)) {
    if (overview || !rows.length) (rows[0] ??= []).push({ id: add, width: 1 });
    else rows.push([{ id: add, width: 1 }]);
    history.replaceState(null, "", location.pathname);
  }
  if (!rows.length) rows.push([]);

  const el = (tag, attrs = {}, ...kids) => {
    const e = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs)) if (k.startsWith("on")) e.addEventListener(k.slice(2), v); else if (v !== false) e.setAttribute(k, v === true ? "" : v);
    e.append(...kids);
    return e;
  };
  const button = (label, title, fn, disabled) =>
    el("button", { type: "button", class: "l-btn", title, "aria-label": title, disabled: !!disabled, onclick: () => { fn(); draw(); } }, label);
  const move = (list, i, by) => list.splice(i + by, 0, ...list.splice(i, 1));
  const select = (value, onchange) => {
    const s = el("select", { "aria-label": "Query", onchange: (e) => { onchange(e.target.value); draw(); } },
      ...(value ? [] : [el("option", { value: "" }, "choose a query…")]),
      ...queries.map((q) => el("option", { value: q.id, selected: q.id === value }, `${q.title} (${q.chart})`)));
    return s;
  };

  let ready = false; // the first draw is no change
  let draw = function () {
    if (ready) window.runbookChanged?.();
    ready = true;
    field.value = overview ? rows.flat().map((p) => p.id).join(" ") : rows.map((r) => r.filter((p) => p.id).map((p) => p.id + ":" + p.width).join(" ")).join("\n");
    box.replaceChildren(...rows.map((row, ri) => {
      const sum = row.reduce((n, p) => n + p.width, 0);
      const head = overview ? el("div") : el("div", { class: "l-rowhead" },
        el("span", { class: sum > MAX ? "l-sum over" : "l-sum" }, `Row ${ri + 1}` + (sum > MAX ? `: widths add up to ${sum}, at most ${MAX}` : "")),
        button("↑", "Move row up", () => move(rows, ri, -1), ri === 0),
        button("↓", "Move row down", () => move(rows, ri, 1), ri === rows.length - 1),
        button("×", "Remove row", () => rows.splice(ri, 1)));
      const cells = row.map((p, pi) => {
        const q = byId.get(p.id);
        return el("div", { class: "l-cell", style: overview ? "" : `flex-grow:${p.width}`, "data-r": ri, "data-p": pi },
          el("div", { class: "l-top" }, el("span", { class: "l-grip", draggable: "true", title: "Drag to move", "aria-hidden": "true" }, "⠿"), select(p.id, (v) => (p.id = v))),
          q?.needs ? el("p", { class: "muted l-note" }, overview ? "needs a value without default: cannot be on the overview" : "shows a form until its value is given") : "",
          el("div", { class: "l-tools" },
            overview ? "" : el("label", {}, "width ", el("select", { onchange: (e) => { p.width = +e.target.value; draw(); } },
              ...[1, 2, 3, 4, 5, 6].map((n) => el("option", { selected: n === p.width }, String(n))))),
            button("←", "Move left", () => move(row, pi, -1), pi === 0),
            button("→", "Move right", () => move(row, pi, 1), pi === row.length - 1),
            !overview && ri > 0 ? button("↥", "Into the row above", () => rows[ri - 1].push(...row.splice(pi, 1))) : "",
            !overview && ri < rows.length - 1 ? button("↧", "Into the row below", () => rows[ri + 1].unshift(...row.splice(pi, 1))) : "",
            button("×", "Remove", () => row.splice(pi, 1))));
      });
      const used = new Set(rows.flat().map((p) => p.id));
      const free = queries.find((q) => !used.has(q.id));
      return el("div", { class: "l-row" }, head, el("div", { class: "l-cells", "data-r": ri }, ...cells,
        el("button", { type: "button", class: "l-add", onclick: () => { row.push({ id: free?.id || "", width: 1 }); draw(); } }, "+ Panel")));
    }));
  };
  // drag a panel by its grip: onto a panel to go before it, onto a row's
  // free space to go to its end, onto "new row" to start one
  let from = null;
  const clear = () => box.querySelectorAll(".drop").forEach((e) => e.classList.remove("drop"));
  box.addEventListener("dragstart", (e) => {
    const cell = e.target.closest?.(".l-cell");
    if (!cell || !e.target.classList.contains("l-grip")) return;
    from = { r: +cell.dataset.r, p: +cell.dataset.p };
    e.dataTransfer.effectAllowed = "move";
    e.dataTransfer.setData("text/plain", "panel");
    e.dataTransfer.setDragImage(cell, 20, 20);
    requestAnimationFrame(() => { cell.classList.add("dragging"); box.classList.add("dragging"); });
  });
  const target = (e) => e.target.closest?.(".l-cell, .l-cells, .l-newrow");
  box.addEventListener("dragover", (e) => {
    const t = from && target(e);
    if (!t) return;
    e.preventDefault();
    clear();
    t.classList.add("drop");
  });
  box.addEventListener("drop", (e) => {
    const t = from && target(e);
    if (!t) return;
    e.preventDefault();
    const [panel] = rows[from.r].splice(from.p, 1);
    if (t.classList.contains("l-newrow")) rows.push([panel]);
    else {
      const r = +t.dataset.r;
      let at = t.classList.contains("l-cell") ? +t.dataset.p : rows[r].length;
      if (r === from.r && t.classList.contains("l-cell") && from.p < at) at--; // it left a gap before
      rows[r].splice(at, 0, panel);
    }
    if (!overview) rows = rows.filter((row, i) => row.length || i === rows.length - 1 || false);
    from = null;
    draw();
  });
  box.addEventListener("dragend", () => { from = null; clear(); box.classList.remove("dragging"); box.querySelectorAll(".dragging").forEach((c) => c.classList.remove("dragging")); });
  const _draw = draw;
  draw = () => { _draw(); if (!overview) box.append(el("div", { class: "l-newrow" }, "Drop here for a new row")); };

  const addRow = form.querySelector("[data-l=add-row]");
  if (addRow) addRow.addEventListener("click", () => { rows.push([]); draw(); });
  form.querySelector("[data-l=new-query]").addEventListener("click", () => {
    const fields = {};
    for (const k of ["title", "description", "id"]) if (form.elements[k] && !form.elements[k].disabled) fields[k] = form.elements[k].value;
    sessionStorage.setItem(key, JSON.stringify({ rows, fields }));
  });
  draw();
})();

// Unsaved changes: forms marked data-guard ask before their page is left.
// The app asks the page (runbookDirty) before Back, closing a tab and
// quitting.
(function () {
  const form = document.querySelector("form[data-guard]");
  if (!form) return;
  // a form sent back (preview, refused save) still holds what was typed
  let dirty = document.body.hasAttribute("data-unsaved");
  window.runbookChanged = () => (dirty = true);
  window.runbookDirty = () => dirty;
  form.addEventListener("input", () => (dirty = true));
  form.addEventListener("change", () => (dirty = true));
  form.addEventListener("submit", () => (dirty = false));
  const ask = () => confirm("Leave without saving? Your changes are lost.");
  document.addEventListener("click", (e) => {
    const a = e.target.closest("a[href]");
    if (!dirty || !a || a.hasAttribute("data-keep") || e.metaKey || e.ctrlKey || e.shiftKey || a.target) return;
    if (a.getAttribute("href").startsWith("#")) return;
    if (ask()) dirty = false;
    else { e.preventDefault(); e.stopImmediatePropagation(); }
  }, true);
  window.addEventListener("beforeunload", (e) => { if (dirty) e.preventDefault(); }); // browsers
})();
