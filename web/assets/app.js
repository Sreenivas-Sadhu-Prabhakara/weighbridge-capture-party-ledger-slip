/* Weighbridge Capture & Party-Ledger Slip — the local interface.
 *
 * Every rule lives in the Go package behind /api: the net, the replay, the hash
 * chain, the verification clock. This file reads the answers and draws them; it
 * works nothing out for itself, so there is no second copy of any rule to drift
 * out of step with the one that is tested.
 *
 * Everything is built with createElement and textContent, never innerHTML: a
 * party name or a note is whatever the operator typed, and it goes into the page
 * as text and never as markup. No inline style is ever set, so the strict policy
 * in the document head stays strict. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var n = document.createElement(tag);
    if (className) n.className = className;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function query(params) {
    var parts = [];
    Object.keys(params).forEach(function (k) {
      var v = params[k];
      if (v === undefined || v === null || v === "") return;
      parts.push(encodeURIComponent(k) + "=" + encodeURIComponent(v));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }

  function api(method, path, body) {
    var opts = { method: method, headers: {} };
    if (body !== undefined) {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(body);
    }
    return fetch(path, opts).then(function (res) {
      var type = res.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!res.ok) throw new Error("the tool returned " + res.status);
        return res.text();
      }
      return res.json().then(function (payload) {
        if (!res.ok) throw new Error((payload && payload.error) || ("the tool returned " + res.status));
        return payload;
      });
    });
  }

  function fmtKg(n) {
    if (n === null || n === undefined || isNaN(n)) return "—";
    var neg = n < 0, s = String(Math.abs(Math.trunc(n))), out = "";
    for (var i = 0; i < s.length; i++) {
      if (i > 0 && (s.length - i) % 3 === 0) out += ",";
      out += s[i];
    }
    return (neg ? "-" : "") + out;
  }

  var state = null;
  var mode = { supersedes: 0, void: false }; // the record form's correction mode

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function show(name) {
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      var panel = byId("panel-" + b.getAttribute("data-tab"));
      if (panel) panel.hidden = !on;
    });
    flash("");
    if (name === "parties") loadParties();
    if (name === "reconcile") runRecon();
    if (name === "log") byId("verify-answer") && clear(byId("verify-answer"));
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); }); });

  /* ---------- verification banner ---------- */

  function drawVerification(v) {
    var box = byId("verification-banner");
    clear(box);
    box.hidden = false;
    box.setAttribute("data-state", v.state);
    var label = { unrecorded: "Verification not recorded", valid: "Verification current",
      dueSoon: "Reverification due soon", overdue: "Verification lapsed" }[v.state] || v.state;
    box.appendChild(el("span", "vstate", label + "."));
    box.appendChild(document.createTextNode(" " + v.note));
  }

  /* ---------- record a weighing ---------- */

  function stripCommas(s) { return (s || "").replace(/,/g, "").trim(); }

  function updateNet() {
    var box = byId("net-preview");
    if (mode.void) { box.textContent = "cancellation"; box.className = "netbox bad"; return; }
    var g = Number(stripCommas(byId("p-gross").value));
    var t = Number(stripCommas(byId("p-tare").value));
    if (byId("p-gross").value.trim() === "" || byId("p-tare").value.trim() === "" || isNaN(g) || isNaN(t)) {
      box.textContent = "—"; box.className = "netbox"; return;
    }
    if (g <= t) { box.textContent = "gross must exceed tare"; box.className = "netbox bad"; return; }
    box.textContent = fmtKg(g - t); box.className = "netbox";
  }
  ["p-gross", "p-tare"].forEach(function (id) { byId(id).addEventListener("input", updateNet); });

  function enterCorrection(entry) {
    mode = { supersedes: entry.seq, void: false };
    byId("weigh-weights").hidden = false;
    byId("correction-banner").hidden = false;
    byId("correction-text").textContent =
      "Correcting entry #" + entry.seq + ". The original stays on the log, struck through; this becomes the weighing in force.";
    byId("p-party").value = entry.party || "";
    byId("p-vehicle").value = entry.vehicle || "";
    byId("p-material").value = entry.material || "";
    byId("p-direction").value = entry.direction || "in";
    byId("p-gross").value = String(entry.grossKg); // plain digits: reads back through the same parser
    byId("p-tare").value = String(entry.tareKg);
    byId("p-weighed").value = entry.weighedAt || nowLocal();
    byId("p-note").value = entry.note || "";
    byId("weigh-save").textContent = "Save the correction";
    updateNet();
    show("record"); window.scrollTo(0, 0); byId("p-reason").focus();
  }

  function enterVoid(entry) {
    mode = { supersedes: entry.seq, void: true };
    byId("weigh-weights").hidden = true;
    byId("correction-banner").hidden = false;
    byId("correction-text").textContent =
      "Cancelling entry #" + entry.seq + " (" + entry.party + ", " + entry.vehicle + "). Its net is removed from every total; the entry stays on the log.";
    byId("p-party").value = entry.party || "";
    byId("p-vehicle").value = entry.vehicle || "";
    byId("p-weighed").value = nowLocal();
    byId("weigh-save").textContent = "Record the cancellation";
    updateNet();
    show("record"); window.scrollTo(0, 0); byId("p-reason").focus();
  }

  function clearMode() {
    mode = { supersedes: 0, void: false };
    byId("correction-banner").hidden = true;
    byId("weigh-weights").hidden = false;
    byId("p-reason").value = "";
    byId("weigh-save").textContent = "Record this weighing";
  }
  byId("correction-cancel").addEventListener("click", function () { byId("weigh-form").reset(); });

  function nowLocal() { return state ? state.now : ""; }

  byId("weigh-form").addEventListener("reset", function () {
    window.setTimeout(function () {
      clearMode();
      byId("p-weighed").value = nowLocal(); // "now" taken fresh, never a stale value
      updateNet();
    }, 0);
  });

  byId("weigh-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var draft = {
      party: byId("p-party").value,
      vehicle: byId("p-vehicle").value,
      material: byId("p-material").value,
      direction: byId("p-direction").value,
      gross: mode.void ? "" : byId("p-gross").value,
      tare: mode.void ? "" : byId("p-tare").value,
      weighedAt: byId("p-weighed").value,
      note: byId("p-note").value,
      supersedes: mode.supersedes,
      void: mode.void,
      reason: byId("p-reason").value
    };
    api("POST", "api/weighment", draft)
      .then(function (res) {
        var what = mode.void ? "Cancellation" : (mode.supersedes ? "Correction" : "Weighing");
        clearMode();
        byId("weigh-form").reset();
        var msg = what + " recorded as entry #" + res.entry.seq + ".";
        if (res.warnings && res.warnings.length) msg += " " + res.warnings.join(" ");
        flash(msg, "ok");
        return refresh().then(function () { renderSlip(res.entry); });
      })
      .catch(fail);
  });

  /* ---------- the log ---------- */

  function labelCell(tr, label, node) {
    var td = el("td");
    td.setAttribute("data-label", label);
    if (typeof node === "string" || typeof node === "number") td.textContent = String(node);
    else if (node) td.appendChild(node);
    tr.appendChild(td);
    return td;
  }

  function drawLog() {
    var body = byId("log-table").querySelector("tbody");
    clear(body);
    byId("log-empty").hidden = state.rows.length > 0;

    state.rows.forEach(function (row) {
      var e = row.entry;
      var tr = el("tr", row.effective ? null : "inactive");

      labelCell(tr, "#", e.seq);
      labelCell(tr, "Weighed", (e.weighedAt || "").replace("T", " "));
      var party = el("td");
      party.setAttribute("data-label", "Party");
      party.appendChild(el("strong", null, e.party));
      if (row.kind === "correction") party.appendChild(el("span", "sub2", "correction of #" + e.supersedes));
      if (row.kind === "cancellation") party.appendChild(el("span", "sub2", "cancellation of #" + e.supersedes));
      tr.appendChild(party);
      labelCell(tr, "Vehicle", e.vehicle);
      labelCell(tr, "Material", e.material || "—");

      var g = labelCell(tr, "Gross", e.void ? "—" : fmtKg(e.grossKg) + " kg");
      g.className = "num";
      if (!e.void && !row.grossOnDivision) g.appendChild(el("span", "offdiv", "off step"));
      var tcell = labelCell(tr, "Tare", e.void ? "—" : fmtKg(e.tareKg) + " kg");
      tcell.className = "num";
      if (!e.void && !row.tareOnDivision) tcell.appendChild(el("span", "offdiv", "off step"));
      var net = labelCell(tr, "Net", e.void ? "—" : fmtKg(row.netKg) + " kg");
      net.className = "num";

      labelCell(tr, "Dir", e.void ? "—" : (e.direction === "out" ? "out" : "in"));

      var standing;
      if (row.supersededBy) standing = el("span", "st gone", "superseded by #" + row.supersededBy);
      else if (e.void) standing = el("span", "st gone", "cancellation");
      else standing = el("span", "st inforce", "in force");
      labelCell(tr, "Standing", standing);

      var acts = el("td", "acts");
      acts.setAttribute("data-label", "");
      var slip = el("button", null, "Slip");
      slip.type = "button";
      slip.addEventListener("click", function () { renderSlip(e); });
      acts.appendChild(slip);
      if (row.effective && !e.void) {
        var corr = el("button", null, "Correct");
        corr.type = "button";
        corr.addEventListener("click", function () { enterCorrection(e); });
        acts.appendChild(corr);
        var v = el("button", "danger", "Cancel");
        v.type = "button";
        v.addEventListener("click", function () { enterVoid(e); });
        acts.appendChild(v);
      }
      tr.appendChild(acts);
      body.appendChild(tr);
    });
  }

  byId("verify-run").addEventListener("click", function () {
    api("GET", "api/verify").then(function (v) {
      var host = byId("verify-answer");
      clear(host);
      var box = el("div", "verify " + (v.ok ? "ok" : "bad"));
      box.appendChild(el("strong", null, v.ok ? "Log intact. " : "Log tampered with. "));
      box.appendChild(document.createTextNode(v.detail + " (" + v.count + " entries checked.)"));
      host.appendChild(box);
    }).catch(fail);
  });

  /* ---------- party ledger ---------- */

  function loadParties() {
    return api("GET", "api/party-ledger").then(function (res) {
      var look = byId("lookalikes");
      clear(look);
      (res.lookAlikes || []).forEach(function (p) {
        var n = el("div", "lookalike");
        n.appendChild(document.createTextNode("Two parties look alike: "));
        n.appendChild(el("b", null, p.a));
        n.appendChild(document.createTextNode(" and "));
        n.appendChild(el("b", null, p.b));
        n.appendChild(document.createTextNode(". If they are the same customer, record future weighings under one spelling."));
        look.appendChild(n);
      });

      var body = byId("parties-table").querySelector("tbody");
      clear(body);
      byId("parties-empty").hidden = res.lines.length > 0;
      res.lines.forEach(function (line) {
        var tr = el("tr");
        labelCell(tr, "Party", el("strong", null, line.party));
        var inc = labelCell(tr, "In, kg", fmtKg(line.inNetKg)); inc.className = "num";
        var outc = labelCell(tr, "Out, kg", fmtKg(line.outNetKg)); outc.className = "num";
        var net = labelCell(tr, "Net total, kg", fmtKg(line.netKg)); net.className = "num";
        var cnt = labelCell(tr, "Weighings", line.count); cnt.className = "num";
        body.appendChild(tr);
      });
    }).catch(fail);
  }

  /* ---------- daily reconciliation ---------- */

  function runRecon() {
    var day = byId("recon-day").value;
    byId("recon-export").setAttribute("href", "api/reconciliation.csv" + query({ day: day }));
    return api("GET", "api/reconciliation" + query({ day: day })).then(drawRecon).catch(fail);
  }

  function countCard(label, value, lead) {
    var c = el("div", "c" + (lead ? " lead" : ""));
    c.appendChild(el("div", "n", value));
    c.appendChild(el("div", "l", label));
    return c;
  }

  function drawRecon(r) {
    var host = byId("recon-body");
    clear(host);
    host.appendChild(el("h3", "sub", "Totals for " + r.day));
    if (r.count === 0) {
      host.appendChild(el("p", "empty", "No weighings in force on this day."));
      return;
    }
    var counts = el("div", "counts");
    counts.appendChild(countCard("Net total, kg", fmtKg(r.totalNetKg), true));
    counts.appendChild(countCard("In, kg", fmtKg(r.inNetKg)));
    counts.appendChild(countCard("Out, kg", fmtKg(r.outNetKg)));
    counts.appendChild(countCard("Weighings", r.count));
    host.appendChild(counts);
    if (r.corrections > 0) {
      host.appendChild(el("p", "recon-note",
        r.corrections + " correction(s) or cancellation(s) are dated this day — that is why a total may not match the raw paper slips."));
    }

    var wrap = el("div", "tablewrap");
    wrap.setAttribute("tabindex", "0");
    var table = el("table", "breakdown board");
    var thead = el("thead");
    var htr = el("tr");
    ["Party", "In, kg", "Out, kg", "Net, kg", "Weighings"].forEach(function (h, i) {
      var th = el("th", i > 0 ? "num" : null, h);
      htr.appendChild(th);
    });
    thead.appendChild(htr);
    table.appendChild(thead);
    var tb = el("tbody");
    r.parties.forEach(function (line) {
      var tr = el("tr");
      labelCell(tr, "Party", el("strong", null, line.party));
      var a = labelCell(tr, "In, kg", fmtKg(line.inNetKg)); a.className = "num";
      var b = labelCell(tr, "Out, kg", fmtKg(line.outNetKg)); b.className = "num";
      var c = labelCell(tr, "Net, kg", fmtKg(line.netKg)); c.className = "num";
      var d = labelCell(tr, "Weighings", line.count); d.className = "num";
      tb.appendChild(tr);
    });
    table.appendChild(tb);
    wrap.appendChild(table);
    host.appendChild(wrap);
  }

  byId("recon-day").addEventListener("change", runRecon);
  byId("recon-print").addEventListener("click", function () { printWith("recon"); });

  /* ---------- the weight slip ---------- */

  function slipRow(dl, term, value) {
    dl.appendChild(el("dt", null, term));
    dl.appendChild(el("dd", null, value || "—"));
  }
  function weightBox(label, value, cls) {
    var box = el("div", cls || null);
    box.appendChild(el("div", "l", label));
    box.appendChild(el("div", "v", value));
    return box;
  }

  function renderSlip(entry) {
    var s = state.settings;
    var host = byId("slip-sheet");
    clear(host);
    host.hidden = false;

    var slip = el("div", "slip");
    var top = el("div", "slip-top");
    var left = el("div");
    left.appendChild(el("h3", null, s.businessName || "Weighbridge"));
    var wbLine = (s.weighbridgeName ? s.weighbridgeName + " · " : "") + (s.locality || "");
    if (wbLine.trim()) left.appendChild(el("p", "wb", wbLine));
    top.appendChild(left);
    top.appendChild(el("span", "slip-no", "Slip #" + entry.seq));
    slip.appendChild(top);

    var dl = el("dl");
    slipRow(dl, "Weighed at", (entry.weighedAt || "").replace("T", " "));
    slipRow(dl, "Party", entry.party);
    slipRow(dl, "Vehicle", entry.vehicle);
    slipRow(dl, "Material / job", entry.material);
    slipRow(dl, "Direction", entry.direction === "out" ? "Out — dispatched" : "In — received");
    if (entry.supersedes) slipRow(dl, entry.void ? "Cancels" : "Corrects", "entry #" + entry.supersedes + (entry.reason ? " — " + entry.reason : ""));
    slip.appendChild(dl);

    if (entry.void) {
      slip.appendChild(el("div", "void-stamp", "CANCELLED"));
    } else {
      var weights = el("div", "weights");
      weights.appendChild(weightBox("Gross, kg", fmtKg(entry.grossKg)));
      weights.appendChild(weightBox("Tare, kg", fmtKg(entry.tareKg)));
      weights.appendChild(weightBox("Net, kg", fmtKg(entry.grossKg - entry.tareKg), "net"));
      slip.appendChild(weights);
    }

    var v = state.verification;
    var ver = el("div", "slip-ver " + v.state);
    ver.textContent = "Weighbridge verification: " + v.note;
    slip.appendChild(ver);

    var foot = el("div", "slip-foot");
    foot.appendChild(document.createTextNode(
      "This slip is Open MSME's own working layout, not a statutory form. Check your State Legal Metrology rules and GST invoicing before using it for any official purpose. "));
    if (s.serialNo) foot.appendChild(document.createTextNode("Weighbridge serial " + s.serialNo + ". "));
    foot.appendChild(document.createTextNode("Entry seal " + (entry.hash || "").slice(0, 16) + "…"));
    slip.appendChild(foot);
    host.appendChild(slip);

    var actions = el("div", "slip-actions");
    var print = el("button", "btn primary", "Print this slip");
    print.type = "button";
    print.addEventListener("click", function () { printWith("slip"); });
    actions.appendChild(print);
    var close = el("button", "btn ghost", "Close");
    close.type = "button";
    close.addEventListener("click", function () { host.hidden = true; });
    actions.appendChild(close);
    host.appendChild(actions);

    host.scrollIntoView({ behavior: "smooth", block: "start" });
  }

  function printWith(kind) {
    document.body.setAttribute("data-print", kind);
    window.print();
    window.setTimeout(function () { document.body.removeAttribute("data-print"); }, 0);
  }

  /* ---------- settings ---------- */

  function drawSettings() {
    var s = state.settings;
    byId("s-business").value = s.businessName || "";
    byId("s-market").value = s.jurisdiction || "OTHER";
    byId("s-weighbridge").value = s.weighbridgeName || "";
    byId("s-locality").value = s.locality || "";
    byId("s-capacity").value = s.capacityKg || 0;
    byId("s-division").value = s.divisionKg || 0;
    byId("s-serial").value = s.serialNo || "";
    byId("s-verified").value = s.verifiedOn || "";
    byId("s-interval").value = s.verificationIntervalMonths || 12;
    byId("s-cert").value = s.certNumber || "";
    byId("s-verifier").value = s.verifier || "";
    byId("data-file").textContent = state.dataFile;
    byId("data-file").setAttribute("title", state.dataFile);
    byId("data-file-full").textContent = state.dataFile;
  }

  byId("settings-save").addEventListener("click", function () {
    var payload = {
      businessName: byId("s-business").value,
      jurisdiction: byId("s-market").value,
      weighbridgeName: byId("s-weighbridge").value,
      locality: byId("s-locality").value,
      serialNo: byId("s-serial").value,
      capacityKg: Number(byId("s-capacity").value) || 0,
      divisionKg: Number(byId("s-division").value) || 0,
      verifiedOn: byId("s-verified").value,
      verificationIntervalMonths: Number(byId("s-interval").value) || 12,
      verifier: byId("s-verifier").value,
      certNumber: byId("s-cert").value
    };
    api("PUT", "api/settings", payload)
      .then(function (fresh) { state = fresh; drawSettings(); drawVerification(fresh.verification); flash("Settings saved.", "ok"); })
      .catch(fail);
  });

  /* ---------- wiring ---------- */

  function refresh() {
    return api("GET", "api/state").then(function (fresh) {
      state = fresh;
      drawVerification(fresh.verification);
      drawSettings();
      drawLog();
      if (!byId("panel-parties").hidden) loadParties();
      if (!byId("panel-reconcile").hidden) runRecon();
      return null;
    });
  }

  api("GET", "api/state")
    .then(function (fresh) {
      state = fresh;
      byId("p-weighed").value = fresh.now;
      byId("recon-day").value = fresh.today;
      byId("recon-export").setAttribute("href", "api/reconciliation.csv" + query({ day: fresh.today }));
      drawVerification(fresh.verification);
      drawSettings();
      drawLog();
      updateNet();
    })
    .catch(function (err) { flash("The tool could not be reached: " + (err.message || err), "bad"); });
})();
