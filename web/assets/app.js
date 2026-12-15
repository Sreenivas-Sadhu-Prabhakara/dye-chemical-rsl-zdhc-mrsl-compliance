/* Dye & Chemical RSL / ZDHC MRSL Compliance Register — the local interface.
 *
 * Every rule lives in the Go package behind /api. This file reads the answers
 * and draws them; it works nothing out for itself, so there is no second copy
 * of the status rules, the expiry arithmetic or the CAS check digit here to
 * drift out of step with the one that is tested.
 *
 * Everything is built with createElement and textContent rather than innerHTML:
 * a trade name, a supplier or a transcribed substance is whatever the operator
 * typed, and it goes into the page as text and never as markup. */
(function () {
  "use strict";

  /* ---------- small helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clear(node) {
    while (node.firstChild) node.removeChild(node.firstChild);
  }

  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message;
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }

  function query(params) {
    var parts = [];
    Object.keys(params).forEach(function (key) {
      var value = params[key];
      if (value === undefined || value === null || value === "") return;
      parts.push(encodeURIComponent(key) + "=" + encodeURIComponent(value));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }

  function api(method, path, body, raw) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = raw ? "text/csv" : "application/json";
      options.body = raw ? body : JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      var type = response.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!response.ok) throw new Error("the tool returned " + response.status);
        return response.text();
      }
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  /* ---------- state the page keeps ---------- */

  var state = null;       // the last /api/state payload
  var heldTo = [];        // the requirement rows being built on the order form

  function asOf() {
    var value = byId("asof").value;
    return value || undefined;
  }

  function recorder() {
    return (byId("recorder").value || "").trim();
  }

  function needRecorder() {
    if (recorder()) return true;
    flash("Put your name in the box at the top first. Every entry in this register carries the name of whoever made it, and it cannot be changed afterwards.", "bad");
    return false;
  }

  function entry(kind, eventOn, payload, extra) {
    var row = { kind: kind, eventOn: eventOn, by: recorder(), payload: payload };
    if (extra) Object.keys(extra).forEach(function (key) { row[key] = extra[key]; });
    return row;
  }

  function tone(status) {
    if (status === "restricted") return "red";
    if (status === "cleared") return "green";
    return "amber";
  }

  function refName(ref) {
    if (!ref) return "";
    return ref.version ? ref.key + " " + ref.version : ref.key + " (no version recorded)";
  }

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));

  function show(name) {
    tabs.forEach(function (button) {
      var on = button.getAttribute("data-tab") === name;
      button.setAttribute("aria-pressed", on ? "true" : "false");
      var panel = byId("panel-" + button.getAttribute("data-tab"));
      if (panel) panel.hidden = !on;
    });
    flash("");
    if (name === "register") drawBoard();
    if (name === "gate") runGate();
  }

  tabs.forEach(function (button) {
    button.addEventListener("click", function () { show(button.getAttribute("data-tab")); });
  });

  /* ---------- the board ---------- */

  function drawCounts(host, counts) {
    clear(host);
    [
      ["red", counts.restricted, "Restricted or failed"],
      ["amber", counts.unassessed, "Unassessed"],
      ["amber", counts.expired, "No current report"],
      ["green", counts.cleared, "Cleared, named version"],
      ["grey", counts.total, "Chemicals in all"]
    ].forEach(function (row) {
      var box = el("div", "c " + row[0]);
      box.appendChild(el("div", "n", row[1]));
      box.appendChild(el("div", "l", row[2]));
      host.appendChild(box);
    });
  }

  function drawHeadline(host, headline, blockers, toneName) {
    clear(host);
    var box = el("div", "verdict " + toneName);
    box.appendChild(el("p", "k", "Where this stands"));
    box.appendChild(el("p", "v", headline));
    if (blockers && blockers.length) {
      var list = el("ul", "reasons");
      blockers.forEach(function (blocker) {
        var item = el("li");
        item.appendChild(el("span", "what", blocker));
        list.appendChild(item);
      });
      box.appendChild(list);
    }
    host.appendChild(box);
  }

  function drawBoard() {
    api("GET", "api/board" + query({ asOf: asOf() })).then(function (board) {
      drawCounts(byId("board-counts"), board.counts);
      var worst = board.counts.restricted > 0 ? "no"
        : (board.counts.unassessed > 0 || board.counts.expired > 0) ? "draft"
          : board.counts.total === 0 ? "unknown" : "yes";
      drawHeadline(byId("board-headline"), board.headline, board.blockers, worst);

      var body = byId("board-table").querySelector("tbody");
      clear(body);
      board.rows.forEach(function (row) {
        var findings = row.findings.length ? row.findings : [null];
        findings.forEach(function (finding, index) {
          var tr = el("tr");
          if (row.status === "restricted") tr.className = "gone";
          var status = el("td");
          if (index === 0) status.appendChild(el("span", "chip " + tone(row.status), row.status));
          tr.appendChild(status);
          var name = el("td");
          if (index === 0) {
            name.appendChild(el("strong", null, row.tradeName));
            if (row.chemicalName) name.appendChild(el("span", "sub2", row.chemicalName));
            name.appendChild(el("span", "sub2", row.chemicalId));
          }
          tr.appendChild(name);
          tr.appendChild(el("td", "mono", index === 0 ? (row.cas || "none recorded") : ""));
          tr.appendChild(el("td", "auth", index === 0 ? (row.supplier || "—") : ""));

          if (!finding) {
            var none = el("td", "detail", "nothing — no restricted substance list is loaded");
            none.colSpan = 3;
            tr.appendChild(none);
            body.appendChild(tr);
            return;
          }
          var against = el("td", "detail");
          against.appendChild(el("span", "mono", refName(finding.ref)));
          against.appendChild(el("span", "sub2", finding.detail));
          if (finding.listLoaded) {
            against.appendChild(el("span", "basis " + (finding.listConfirmed ? "confirmed" : "unconfirmed"),
              finding.listConfirmed ? "confirmed copy" : "unconfirmed copy"));
          }
          tr.appendChild(against);
          var report = el("td", "mono", finding.reportNumber || "none");
          if (finding.reportLab) report.appendChild(el("span", "sub2", finding.reportLab));
          tr.appendChild(report);
          tr.appendChild(el("td", "mono", finding.expiry && finding.expiry.note
            ? finding.expiry.note
            : (finding.reportExpires || "—")));
          body.appendChild(tr);
        });
      });
      byId("board-empty").hidden = board.rows.length > 0;
    }).catch(fail);
  }

  /* ---------- one chemical's findings, drawn as cards ---------- */

  function drawAssessment(host, row) {
    var card = el("div", "finding " + tone(row.status));
    var head = el("div", "head");
    head.appendChild(el("span", "name", row.tradeName));
    head.appendChild(el("span", "cas", row.cas ? "CAS " + row.cas : "no CAS number recorded"));
    head.appendChild(el("span", "chip " + tone(row.status), row.status));
    card.appendChild(head);

    row.findings.forEach(function (finding) {
      var block = el("div", "against");
      block.appendChild(el("span", "ref", refName(finding.ref)));
      if (finding.listLoaded) {
        block.appendChild(document.createTextNode(" "));
        block.appendChild(el("span", "basis " + (finding.listConfirmed ? "confirmed" : "unconfirmed"),
          finding.listConfirmed ? "confirmed copy" : "unconfirmed copy"));
      }
      block.appendChild(el("p", null, finding.detail));
      if (finding.reportNumber) {
        block.appendChild(el("p", null, "Report " + finding.reportNumber + " from " + finding.reportLab
          + ", issued " + finding.reportIssued + " — " + (finding.expiry && finding.expiry.note ? finding.expiry.note : "no expiry recorded")));
      }
      card.appendChild(block);
    });

    if (row.notes && row.notes.length) {
      var notes = el("ul", "notes");
      row.notes.forEach(function (note) { notes.appendChild(el("li", null, note)); });
      card.appendChild(notes);
    }
    host.appendChild(card);
  }

  /* ---------- the gate ---------- */

  function runGate() {
    var order = byId("gate-order").value;
    var host = byId("gate-answer");
    if (!order) {
      clear(host);
      host.appendChild(el("p", "empty", "No order is open yet. Open one under Buyers' orders — an order carries the production window and the list versions that buyer named, and the gate cannot be answered without them."));
      return;
    }
    api("GET", "api/gate" + query({ order: order, asOf: asOf() })).then(function (gate) {
      clear(host);
      var toneName = gate.decision === "blocked" ? "no"
        : gate.decision === "evidence-complete-but-unverified" ? "draft" : "yes";
      var box = el("div", "verdict " + toneName);
      box.appendChild(el("p", "k", "As of " + gate.asOf + " · " + gate.decision));
      box.appendChild(el("p", "v", gate.statement));
      host.appendChild(box);

      drawCounts(host.appendChild(el("div", "counts")), gate.board.counts);

      if (gate.board.blockers.length) {
        var list = el("ul", "reasons");
        gate.board.blockers.forEach(function (blocker) {
          var item = el("li");
          item.appendChild(el("span", "what", blocker));
          list.appendChild(item);
        });
        host.appendChild(list);
      }

      gate.board.requirements.forEach(function (req) {
        if (req.loaded) return;
        var warn = el("div", "noticebox bad");
        warn.appendChild(el("strong", null, refName(req.ref) + " has not been loaded."));
        warn.appendChild(document.createTextNode(" " + req.source + ". Nothing on this order has been checked against it."));
        host.appendChild(warn);
      });

      gate.board.rows.forEach(function (row) { drawAssessment(host, row); });

      var wrap = el("div", "finding");
      var wrapHead = el("div", "head");
      wrapHead.appendChild(el("span", "name", "What this answer is not"));
      wrap.appendChild(wrapHead);
      var caveats = el("ul", "notes");
      gate.caveats.forEach(function (caveat) { caveats.appendChild(el("li", null, caveat)); });
      wrap.appendChild(caveats);
      host.appendChild(wrap);
    }).catch(fail);
  }

  function runGateChemical() {
    var order = byId("gate-order").value;
    var chemical = byId("gate-chemical").value;
    if (!order || !chemical) {
      flash("Choose an order and a chemical.", "bad");
      return;
    }
    api("GET", "api/gate-chemical" + query({ order: order, chemical: chemical, asOf: asOf() })).then(function (out) {
      var host = byId("gate-answer");
      clear(host);
      var box = el("div", "verdict " + (out.assessment.status === "cleared" ? "yes" : out.assessment.status === "restricted" ? "no" : "draft"));
      box.appendChild(el("p", "k", "Order " + out.order.ref + " for " + out.order.buyer
        + " · production " + out.order.from + " to " + out.order.to));
      box.appendChild(el("p", "v", out.assessment.headline));
      host.appendChild(box);
      drawAssessment(host, out.assessment);
    }).catch(fail);
  }

  /* ---------- loaded lists ---------- */

  function drawLists() {
    var host = byId("lists-loaded");
    clear(host);
    if (!state.lists.length) {
      host.appendChild(el("p", "empty", "No list is loaded. Until one is, this tool marks nothing as safe: every chemical reads unassessed."));
      return;
    }
    var grid = el("div", "listgrid");
    state.lists.forEach(function (list) {
      var card = el("div", "listcard");
      card.appendChild(el("h4", null, list.name));
      card.appendChild(el("div", "ver", list.version));
      var dl = el("dl");
      function row(key, value) {
        dl.appendChild(el("dt", null, key));
        dl.appendChild(el("dd", null, value));
      }
      row("issued by", list.issuer || "not recorded");
      row("list dated", list.dated || "not recorded");
      row("loaded on", list.loadedOn);
      row("substances", list.substances.length + " transcribed by you");
      row("your copy", list.source || "not recorded");
      row("confirmed", list.confirmed ? "yes, by " + list.confirmedBy + " on " + list.confirmedOn
        : "NO — every verdict resting on it is unverified");
      card.appendChild(dl);
      var acts = el("p", "acts");
      var link = el("a", null, "download this copy");
      link.href = "api/list.csv" + query({ key: list.key, version: list.version });
      acts.appendChild(link);
      card.appendChild(acts);
      grid.appendChild(card);
    });
    host.appendChild(grid);
  }

  function drawOrders() {
    var host = byId("orders-list");
    clear(host);
    if (!state.orders.length) {
      host.appendChild(el("p", "empty", "No order is open."));
      return;
    }
    var grid = el("div", "orderlist");
    state.orders.forEach(function (order) {
      var card = el("div", "ordercard");
      card.appendChild(el("h4", null, order.ref + " · " + order.buyer));
      card.appendChild(el("p", null, "production " + order.from + " to " + order.to));
      card.appendChild(el("p", null, "held to: " + order.heldTo.map(refName).join(", ")));
      var list = el("ul");
      if (!order.chemicals.length) {
        list.appendChild(el("li", null, "no chemical on it yet"));
      }
      order.chemicals.forEach(function (id) { list.appendChild(el("li", null, id)); });
      card.appendChild(list);
      grid.appendChild(card);
    });
    host.appendChild(grid);
  }

  function drawInstruments() {
    var host = byId("instruments");
    clear(host);
    state.instruments.forEach(function (instrument) {
      var box = el("div", "instrument");
      box.appendChild(el("h4", null, instrument.name));
      box.appendChild(el("p", "issuer", instrument.issuer));
      box.appendChild(el("p", null, instrument.what));
      box.appendChild(el("p", "caution", instrument.caution));
      host.appendChild(box);
    });
  }

  function drawAudit() {
    var host = byId("chain-state");
    clear(host);
    var box = el("div", "verdict " + (state.chainBreaks.length ? "no" : "yes"));
    box.appendChild(el("p", "k", state.entries.length + " entries"));
    box.appendChild(el("p", "v", state.chainBreaks.length
      ? "The hash chain does not verify."
      : "The hash chain verifies: every row still hashes to what it carries."));
    if (state.chainBreaks.length) {
      var list = el("ul", "reasons");
      state.chainBreaks.forEach(function (brk) {
        var item = el("li");
        item.appendChild(el("span", "what", "entry " + brk.seq + " (row " + (brk.index + 1) + ")"));
        item.appendChild(el("span", "where", brk.reason));
        list.appendChild(item);
      });
      box.appendChild(list);
    }
    host.appendChild(box);

    var body = byId("audit-table").querySelector("tbody");
    clear(body);
    state.entries.forEach(function (row) {
      var tr = el("tr");
      var supersededBy = state.superseded ? state.superseded[row.seq] : 0;
      if (supersededBy) tr.className = "superseded";
      tr.appendChild(el("td", "mono", row.seq));
      var what = el("td");
      what.appendChild(el("span", null, row.kind));
      if (row.supersedes) what.appendChild(el("span", "sub2", "supersedes entry " + row.supersedes + ": " + row.reason));
      if (supersededBy) what.appendChild(el("span", "sub2", "superseded by entry " + supersededBy));
      tr.appendChild(what);
      tr.appendChild(el("td", "mono", auditSubject(row)));
      tr.appendChild(el("td", "mono", row.eventOn));
      tr.appendChild(el("td", "mono", (row.recordedAt || "").replace("T", " ").replace(/\..*/, "")));
      tr.appendChild(el("td", null, row.by));
      tr.appendChild(el("td", "detail", auditSummary(row)));
      tr.appendChild(el("td", "mono", (row.hash || "").slice(0, 10)));
      body.appendChild(tr);
    });
    byId("audit-empty").hidden = state.entries.length > 0;
  }

  function auditSubject(row) {
    var p = row.payload || {};
    if (row.kind === "list-loaded" || row.kind === "list-confirmed") {
      return refName({ key: p.listKey, version: p.listVersion });
    }
    if (row.kind === "order-opened") return p.orderRef;
    if (row.kind === "order-chemical") return p.orderRef + " / " + p.chemicalId;
    if (row.kind === "retraction") return "entry " + row.supersedes;
    return p.chemicalId || "";
  }

  function auditSummary(row) {
    var p = row.payload || {};
    switch (row.kind) {
      case "list-loaded":
        return p.listName + ", " + ((p.substances || []).length) + " substances, from: " + (p.listSource || "not recorded");
      case "list-confirmed":
        return "confirmed against: " + (p.listSource || "");
      case "chemical-added":
        return p.tradeName + " (" + (p.cas || "no CAS recorded") + ") from " + (p.supplier || "supplier not recorded");
      case "report-filed":
        return "report " + p.reportNumber + " from " + p.lab + " vs " + (p.testedTo || []).map(refName).join(" + ")
          + ": " + p.outcome + ", expires " + (p.expiresOn || "no expiry recorded");
      case "declaration-recorded":
        return p.claimedBy + " claims: " + p.claim + " (a claim, not a test result)";
      case "programme-status":
        return p.programme + " recorded as " + p.level;
      case "order-opened":
        return p.buyer + ", production " + p.from + " to " + p.to + ", held to " + (p.heldTo || []).map(refName).join(" + ");
      case "order-chemical":
        return "put on the order's bill of chemicals";
      case "retraction":
        return "withdrawn: " + row.reason;
    }
    return "";
  }

  /* ---------- the pack ---------- */

  function runPack() {
    var order = byId("pack-order").value;
    byId("pack-txt").href = "api/pack.txt" + query({ order: order, asOf: asOf() });
    byId("pack-csv").href = "api/pack.csv" + query({ order: order, asOf: asOf() });
    api("GET", "api/pack" + query({ order: order, asOf: asOf() })).then(function (pack) {
      var host = byId("pack-answer");
      clear(host);
      var box = el("div", "verdict " + (pack.complete ? "yes" : pack.stamp === "COMPLETE AS RECORDED" ? "yes" : "draft"));
      box.appendChild(el("p", "k", pack.layoutName + " · " + pack.layoutVersion));
      box.appendChild(el("p", "v", pack.stamp));
      if (pack.refusal) box.appendChild(el("p", "sub", pack.refusal));
      box.appendChild(el("p", "sub", pack.board.headline));
      host.appendChild(box);

      drawCounts(host.appendChild(el("div", "counts")), pack.board.counts);

      var lists = el("div", "listgrid");
      pack.board.requirements.forEach(function (req) {
        var card = el("div", "listcard");
        card.appendChild(el("h4", null, req.loaded ? req.loaded.name : refName(req.ref)));
        card.appendChild(el("div", "ver", req.ref.version));
        var dl = el("dl");
        function row(key, value) {
          dl.appendChild(el("dt", null, key));
          dl.appendChild(el("dd", null, value));
        }
        if (req.loaded) {
          row("loaded on", req.loaded.loadedOn);
          row("substances", req.loaded.substances.length);
          row("confirmed", req.loaded.confirmed ? "yes" : "NO");
        } else {
          row("loaded", "NOT LOADED — nothing was checked against it");
        }
        row("required", req.source);
        card.appendChild(dl);
        lists.appendChild(card);
      });
      host.appendChild(lists);

      pack.board.rows.forEach(function (row) { drawAssessment(host, row); });

      host.appendChild(el("p", "note", pack.disclosure));
    }).catch(fail);
  }

  /* ---------- filling the selects ---------- */


  // Every option gets an explicit value, including the placeholder. An option
  // without one submits its own label text, and a placeholder reading
  // "— choose —" arriving at the server as a list key is exactly the kind of
  // silent nonsense this register cannot afford.
  function fillSelect(id, items, placeholder) {
    var select = byId(id);
    if (!select) return;
    var previous = select.value;
    clear(select);
    if (placeholder !== null) {
      var first = el("option", null, placeholder);
      first.value = "";
      select.appendChild(first);
    }
    items.forEach(function (item) {
      var option = el("option", null, item.label);
      option.value = item.value;
      select.appendChild(option);
    });
    if (previous) select.value = previous;
  }

  function chemicalOptions() {
    return state.chemicals.map(function (c) {
      return { value: c.id, label: c.tradeName + " (" + c.id + ")" };
    });
  }

  function orderOptions() {
    return state.orders.map(function (o) {
      return { value: o.ref, label: o.ref + " · " + o.buyer + " · " + o.from + " to " + o.to };
    });
  }

  function listKeyOptions() {
    var seen = {};
    var out = [];
    state.lists.forEach(function (l) {
      if (seen[l.key]) return;
      seen[l.key] = true;
      out.push({ value: l.key, label: l.name + " (" + l.key + ")" });
    });
    state.instruments.forEach(function (instrument) {
      if (seen[instrument.key]) return;
      seen[instrument.key] = true;
      out.push({ value: instrument.key, label: instrument.name + " (" + instrument.key + ") — not loaded" });
    });
    return out;
  }

  function loadedListOptions() {
    return state.lists.map(function (l) {
      return { value: l.key + "\u0000" + l.version, label: l.name + " " + l.version + (l.confirmed ? " (confirmed)" : " (not confirmed)") };
    });
  }

  function fillEverySelect() {
    fillSelect("gate-order", orderOptions(), "— no order chosen —");
    fillSelect("gate-chemical", chemicalOptions(), "— no chemical chosen —");
    fillSelect("r-chemical", chemicalOptions(), "— choose a chemical —");
    fillSelect("d-chemical", chemicalOptions(), "— choose a chemical —");
    fillSelect("b-chemical", chemicalOptions(), "— choose a chemical —");
    fillSelect("b-order", orderOptions(), "— choose an order —");
    fillSelect("pack-order", orderOptions(), "the whole register, not one order");
    fillSelect("r-list", listKeyOptions(), "— choose the list the report names —");
    fillSelect("o-held-key", listKeyOptions(), "— choose a list —");
    fillSelect("k-list", loadedListOptions(), "— choose a loaded list —");
    fillSelect("l-instrument", state.instruments.map(function (i) {
      return { value: i.key, label: i.name };
    }), "— none, I will type my own —");
  }

  /* ---------- the forms ---------- */

  function post(row, afterwards) {
    return api("POST", "api/entry", row).then(function (saved) {
      flash("Recorded as entry " + saved.seq + ". It cannot be edited or deleted; a mistake is corrected with a new entry that supersedes it.", "ok");
      return refresh().then(function () { if (afterwards) afterwards(saved); });
    }).catch(fail);
  }

  byId("chemical-form").addEventListener("submit", function (event) {
    event.preventDefault();
    if (!needRecorder()) return;
    post(entry("chemical-added", byId("c-event").value, {
      chemicalId: byId("c-id").value,
      tradeName: byId("c-trade").value,
      chemicalName: byId("c-chemname").value,
      cas: byId("c-cas").value,
      supplier: byId("c-supplier").value,
      form: byId("c-form").value,
      location: byId("c-location").value
    }), function () { byId("chemical-form").reset(); setDateDefaults(); });
  });

  // The CAS number is checked as it is typed, against the same arithmetic the
  // register uses, so a transposition is caught at the form.
  var casTimer = null;
  byId("c-cas").addEventListener("input", function () {
    var raw = byId("c-cas").value;
    if (casTimer) window.clearTimeout(casTimer);
    casTimer = window.setTimeout(function () {
      api("GET", "api/cas" + query({ number: raw })).then(function (out) {
        var note = byId("cas-note");
        note.textContent = out.note;
        note.className = out.valid || !raw.trim() ? "note" : "note bad";
      }).catch(function () { /* the note simply stays as it was */ });
    }, 250);
  });

  byId("report-form").addEventListener("submit", function (event) {
    event.preventDefault();
    if (!needRecorder()) return;
    var key = byId("r-list").value;
    var version = byId("r-version").value.trim();
    if (!key || !version) {
      flash("A report has to name the list and the version printed on it. A report against nothing in particular clears nothing.", "bad");
      return;
    }
    post(entry("report-filed", byId("r-event").value, {
      chemicalId: byId("r-chemical").value,
      reportNumber: byId("r-number").value,
      lab: byId("r-lab").value,
      testedTo: [{ key: key, version: version }],
      issuedOn: byId("r-issued").value,
      expiresOn: byId("r-expires").value,
      outcome: byId("r-outcome").value,
      kept: byId("r-kept").value
    }), function () { byId("report-form").reset(); setDateDefaults(); fillEverySelect(); });
  });

  byId("d-type").addEventListener("change", function () {
    var programme = byId("d-type").value === "programme-status";
    byId("d-programme-fields").hidden = !programme;
    byId("d-declaration-fields").hidden = programme;
  });

  byId("claim-form").addEventListener("submit", function (event) {
    event.preventDefault();
    if (!needRecorder()) return;
    var kind = byId("d-type").value;
    var payload = { chemicalId: byId("d-chemical").value };
    if (kind === "programme-status") {
      payload.programme = byId("d-programme").value;
      payload.level = byId("d-level").value;
      payload.reference = byId("d-reference").value;
      payload.expiresOn = byId("d-expires").value;
    } else {
      payload.claim = byId("d-claim").value;
      payload.claimedBy = byId("d-by").value;
    }
    post(entry(kind, byId("d-event").value, payload), function () {
      byId("claim-form").reset();
      byId("d-programme-fields").hidden = true;
      byId("d-declaration-fields").hidden = false;
      setDateDefaults();
      fillEverySelect();
    });
  });

  byId("l-instrument").addEventListener("change", function () {
    var key = byId("l-instrument").value;
    var note = byId("l-caution");
    note.textContent = "";
    if (!key) return;
    state.instruments.forEach(function (instrument) {
      if (instrument.key !== key) return;
      byId("l-key").value = instrument.key;
      byId("l-name").value = instrument.name;
      byId("l-issuer").value = instrument.issuer;
      note.textContent = instrument.caution;
    });
  });

  byId("list-form").addEventListener("submit", function (event) {
    event.preventDefault();
    if (!needRecorder()) return;
    var file = byId("l-file").files[0];
    var report = byId("list-report");
    clear(report);

    var load = function (substances, warnings) {
      post(entry("list-loaded", byId("l-event").value, {
        listKey: byId("l-key").value,
        listName: byId("l-name").value,
        listVersion: byId("l-version").value,
        listIssuer: byId("l-issuer").value,
        listSource: byId("l-source").value,
        listDated: byId("l-dated").value,
        substances: substances
      }), function () {
        clear(report);
        report.appendChild(el("p", "note", substances.length + " substances were loaded from your own copy. Nothing on this list came from this tool."));
        if (warnings && warnings.length) {
          var list = el("ul", "warn-list");
          warnings.forEach(function (warning) { list.appendChild(el("li", null, warning)); });
          report.appendChild(list);
        }
        byId("list-form").reset();
        setDateDefaults();
      });
    };

    if (!file) {
      // A list with no substances in it is allowed — some operators load the
      // metadata first — but it is called out everywhere as matching nothing.
      load([], []);
      return;
    }
    var reader = new FileReader();
    reader.onload = function () {
      api("POST", "api/parse-list", reader.result, true).then(function (parsed) {
        load(parsed.substances, parsed.warnings);
      }).catch(fail);
    };
    reader.onerror = function () { flash("That file could not be read from your machine.", "bad"); };
    reader.readAsText(file);
  });

  byId("confirm-form").addEventListener("submit", function (event) {
    event.preventDefault();
    if (!needRecorder()) return;
    var parts = byId("k-list").value.split("\u0000");
    if (parts.length !== 2) {
      flash("Choose which loaded list you are confirming.", "bad");
      return;
    }
    post(entry("list-confirmed", byId("k-event").value, {
      listKey: parts[0], listVersion: parts[1], listSource: byId("k-source").value
    }), function () { byId("confirm-form").reset(); setDateDefaults(); });
  });

  function drawHeldTo() {
    var host = byId("o-held");
    clear(host);
    if (!heldTo.length) {
      host.appendChild(el("p", "empty", "No requirement added yet. An order needs at least one."));
      return;
    }
    heldTo.forEach(function (ref, index) {
      var row = el("div", "held-row");
      row.appendChild(el("span", "name2", refName(ref)));
      var loaded = state.lists.some(function (l) { return l.key === ref.key && l.version === ref.version; });
      row.appendChild(el("span", null, loaded ? "you have loaded this version" : "you have NOT loaded this version"));
      var remove = el("button", null, "remove");
      remove.type = "button";
      remove.addEventListener("click", function () {
        heldTo.splice(index, 1);
        drawHeldTo();
      });
      row.appendChild(remove);
      host.appendChild(row);
    });
  }

  byId("o-held-add").addEventListener("click", function () {
    var key = byId("o-held-key").value;
    var version = byId("o-held-version").value.trim();
    if (!key || !version) {
      flash("A requirement needs both the list and the version the buyer named.", "bad");
      return;
    }
    heldTo.push({ key: key, version: version });
    byId("o-held-version").value = "";
    drawHeldTo();
  });

  byId("order-form").addEventListener("submit", function (event) {
    event.preventDefault();
    if (!needRecorder()) return;
    if (!heldTo.length) {
      flash("Add the list versions this buyer holds you to. Without them there is nothing to check the order against.", "bad");
      return;
    }
    post(entry("order-opened", byId("o-event").value, {
      orderRef: byId("o-ref").value,
      buyer: byId("o-buyer").value,
      from: byId("o-from").value,
      to: byId("o-to").value,
      heldTo: heldTo.slice()
    }), function () {
      byId("order-form").reset();
      heldTo = [];
      drawHeldTo();
      setDateDefaults();
    });
  });

  byId("bill-form").addEventListener("submit", function (event) {
    event.preventDefault();
    if (!needRecorder()) return;
    post(entry("order-chemical", byId("b-event").value, {
      orderRef: byId("b-order").value,
      chemicalId: byId("b-chemical").value
    }), function () { setDateDefaults(); });
  });

  byId("retract-form").addEventListener("submit", function (event) {
    event.preventDefault();
    if (!needRecorder()) return;
    post(entry("retraction", byId("x-event").value, {}, {
      supersedes: parseInt(byId("x-seq").value, 10),
      reason: byId("x-reason").value
    }), function () { byId("retract-form").reset(); setDateDefaults(); });
  });

  byId("factory-save").addEventListener("click", function () {
    api("PUT", "api/factory", {
      name: byId("f-name").value,
      locality: byId("f-locality").value,
      market: byId("f-market").value
    }).then(function () {
      flash("Saved. These are settings, not evidence, so no row went into the register.", "ok");
      return refresh();
    }).catch(fail);
  });

  byId("gate-run").addEventListener("click", runGate);
  byId("gate-one").addEventListener("click", runGateChemical);
  byId("gate-order").addEventListener("change", runGate);
  byId("pack-run").addEventListener("click", runPack);
  byId("pack-print").addEventListener("click", function () { window.print(); });
  byId("asof").addEventListener("change", function () {
    drawBoard();
    runGate();
  });
  byId("recorder").addEventListener("change", function () {
    try { window.localStorage.setItem("omsme-rsl-recorder", recorder()); } catch (e) { /* private browsing */ }
  });

  /* ---------- boot ---------- */

  function setDateDefaults() {
    var today = state ? state.today : "";
    ["c-event", "r-event", "d-event", "l-event", "k-event", "o-event", "b-event", "x-event"].forEach(function (id) {
      var input = byId(id);
      if (input && !input.value) input.value = today;
    });
    if (!byId("r-issued").value) byId("r-issued").value = today;
  }

  function refresh() {
    return api("GET", "api/state").then(function (payload) {
      state = payload;
      byId("data-file").textContent = state.dataFile.split("/").pop();
      byId("data-file-full").textContent = state.dataFile;
      byId("no-lists").hidden = state.lists.length > 0;
      byId("chain-broken").hidden = state.chainBreaks.length === 0;
      byId("chain-detail").textContent = state.chainBreaks.length
        ? state.chainBreaks[0].reason + " (entry " + state.chainBreaks[0].seq + "). Open 'The register itself' for all of them."
        : "";
      byId("pack-layout-note").textContent = state.packLayout.disclosure;
      byId("f-name").value = state.factory.name || "";
      byId("f-locality").value = state.factory.locality || "";
      byId("f-market").value = state.factory.market || "";
      fillEverySelect();
      drawLists();
      drawOrders();
      drawInstruments();
      drawAudit();
      drawHeldTo();
      setDateDefaults();
    });
  }

  byId("asof").value = "";
  try {
    byId("recorder").value = window.localStorage.getItem("omsme-rsl-recorder") || "";
  } catch (e) { /* private browsing */ }

  refresh().then(function () {
    show("gate");
  }).catch(function (err) {
    fail(err);
    flash("The tool could not read its own register. Nothing has been changed; the data file is still where it was.", "bad");
  });
})();
