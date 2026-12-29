/* Festival-Aware Rate Suggester — the local interface.
 *
 * Every rule lives in the Go package behind /api: the uplift chosen for a night,
 * the long-weekend detection, the rounding and the money parsing. This file
 * reads the answers and draws them, and works nothing out for itself, so there
 * is no second copy of the pricing logic to drift out of step with the tested
 * one. Text the owner typed goes into the page with textContent, never as
 * markup. */
(function () {
  "use strict";

  /* ---------- helpers ---------- */

  function el(tag, className, text) {
    var n = document.createElement(tag);
    if (className) n.className = className;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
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
      return res.json().then(function (p) {
        if (!res.ok) throw new Error((p && p.error) || ("the tool returned " + res.status));
        return p;
      });
    });
  }

  // Minor units to a grouped major string. Grouping here is cosmetic and
  // international (12,34,567 shown as 1,234,567); the form fields are filled
  // ungrouped so what the owner edits reads straight back through the parser.
  function fmtMoney(minor, currency) {
    var neg = minor < 0;
    var v = Math.abs(minor);
    var whole = Math.floor(v / 100);
    var frac = v % 100;
    var s = String(whole).replace(/\B(?=(\d{3})+(?!\d))/g, ",") + "." + (frac < 10 ? "0" + frac : frac);
    if (neg) s = "-" + s;
    return (currency ? currency + " " : "") + s;
  }
  // Minor units to an ungrouped major string for an input value.
  function toInput(minor) {
    var v = Math.abs(minor);
    return Math.floor(v / 100) + "." + (v % 100 < 10 ? "0" + (v % 100) : v % 100);
  }

  /* ---------- state ---------- */

  var state = null;
  var editingId = "";

  function cur() { return (state && state.settings && state.settings.currency) || ""; }

  function loadState() {
    return api("GET", "api/state").then(function (s) {
      state = s;
      byId("data-file").textContent = s.dataFile;
      byId("data-file-full").textContent = s.dataFile;
      fillSettings(s.settings);
      drawEvents();
      drawLookAlikes();
    });
  }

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
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); }); });

  /* ---------- suggest ---------- */

  function planParams() {
    return { from: byId("s-from").value, to: byId("s-to").value, days: byId("s-to").value ? "" : byId("s-days").value };
  }

  function runSuggest() {
    var p = planParams();
    byId("s-export").setAttribute("href", "api/plan.csv" + query(p));
    api("GET", "api/plan" + query(p)).then(drawPlan).catch(function (e) {
      clear(byId("suggest-head")); clear(byId("suggest-body")); fail(e);
    });
  }

  function drawPlan(plan) {
    flash("");
    var head = byId("suggest-head");
    var body = byId("suggest-body");
    clear(head); clear(body);

    var hd = el("div", "plan-head");
    hd.appendChild(el("h3", null, "Nights " + plan.from + " to " + plan.to));
    hd.appendChild(el("p", null, "Base rate " + fmtMoney(plan.baseRate, plan.currency) +
      (plan.roundStep > 1 ? ", suggestions rounded to the nearest " + fmtMoney(plan.roundStep, plan.currency) : ", suggestions not rounded")));
    head.appendChild(hd);

    // The two honest "nothing special" messages, kept apart.
    if (plan.eventsLoaded === 0) {
      head.appendChild(warn("Your calendar is empty, so every night is the base rate. Add your town's festivals and holidays under the Festival calendar tab — this tool knows none of them.", "bad"));
    } else if (plan.daysWithUplift === 0) {
      head.appendChild(warn("You have " + plan.eventsLoaded + " event(s) in the calendar, but none of them fall in this range, so every night is the base rate.", null));
    }

    (plan.lookAlikes || []).forEach(function (la) {
      head.appendChild(warn("Two spellings of what may be one event: " + la.names.join("  /  ") + ". If they are the same festival, the demand is split across both.", null));
    });

    // Peak summary first.
    var peak = plan.days.filter(function (d) { return d.chosenPct > 0; });
    if (peak.length) {
      var sum = el("p", "peak-sum");
      sum.appendChild(el("strong", null, peak.length + " of " + plan.days.length + " nights"));
      sum.appendChild(document.createTextNode(" carry a suggested uplift."));
      head.appendChild(sum);
    }

    plan.days.forEach(function (d) { body.appendChild(nightRow(d, plan.currency)); });
  }

  function warn(text, level) {
    var p = el("p", "flash");
    p.textContent = text;
    if (level) p.setAttribute("data-level", level);
    return p;
  }

  function nightRow(d, currency) {
    var row = el("div", "night" + (d.chosenPct > 0 ? " up" : ""));

    var date = el("div", "nd");
    date.appendChild(el("span", "dow", d.weekday.slice(0, 3)));
    date.appendChild(el("span", "dt", d.date));
    if (d.weekend) date.appendChild(el("span", "wk", "weekend"));
    row.appendChild(date);

    var rate = el("div", "nr");
    if (d.chosenPct > 0) {
      rate.appendChild(el("span", "was", fmtMoney(d.baseRate, currency)));
      rate.appendChild(el("span", "now", fmtMoney(d.suggested, currency)));
      rate.appendChild(el("span", "up-pill", "+" + d.chosenPct + "%"));
    } else {
      rate.appendChild(el("span", "now", fmtMoney(d.suggested, currency)));
      rate.appendChild(el("span", "lbl", "base"));
    }
    row.appendChild(rate);

    var stay = el("div", "ns");
    stay.appendChild(el("span", "lbl", "min stay"));
    stay.appendChild(el("span", null, d.minStay + (d.minStay === 1 ? " night" : " nights")));
    row.appendChild(stay);

    if (d.roundingAtePct) {
      var note = el("div", "nflag");
      note.textContent = "Rounding erased this " + d.chosenPct + "% uplift — exact would be " + fmtMoney(d.suggestedExact, currency) + ". Lower the rounding step to apply it.";
      row.appendChild(note);
    }

    if (d.reasons && d.reasons.length) {
      var rs = el("div", "reasons2");
      d.reasons.forEach(function (r) {
        var chip = el("span", "rchip " + r.basis);
        var label = r.label + (r.region ? " · " + r.region : "");
        if (r.upliftPct > 0) label += "  +" + r.upliftPct + "%";
        chip.textContent = label;
        rs.appendChild(chip);
      });
      row.appendChild(rs);
    }
    return row;
  }

  byId("s-run").addEventListener("click", runSuggest);
  byId("s-print").addEventListener("click", function () { window.print(); });
  byId("s-to").addEventListener("input", function () { if (byId("s-to").value) byId("s-days").value = ""; });
  byId("s-days").addEventListener("input", function () { if (byId("s-days").value) byId("s-to").value = ""; });

  /* ---------- calendar ---------- */

  function drawEvents() {
    var host = byId("events-body");
    clear(host);
    if (!state.events.length) {
      host.appendChild(el("p", "empty", "No events yet. Add the festivals, fiestas, melas and public holidays for your town below."));
      return;
    }
    state.events.forEach(function (e) {
      var card = el("div", "evt " + e.kind);
      var top = el("div", "evt-top");
      top.appendChild(el("span", "evt-name", e.name));
      top.appendChild(el("span", "basis " + (e.kind === "holiday" ? "convention" : "statute"), e.kind));
      top.appendChild(el("span", "evt-dates", e.start === e.end ? e.start : e.start + " to " + e.end));
      card.appendChild(top);

      var meta = el("div", "evt-meta");
      if (e.region) meta.appendChild(el("span", null, e.region));
      meta.appendChild(el("span", null, "+" + e.upliftPct + "%"));
      meta.appendChild(el("span", null, "min " + e.minStay + " night" + (e.minStay === 1 ? "" : "s")));
      if (e.note) meta.appendChild(el("span", "evt-note", e.note));
      card.appendChild(meta);

      var acts = el("div", "evt-acts");
      var edit = el("button", null, "Edit"); edit.type = "button";
      edit.addEventListener("click", function () { fillEventForm(e); });
      var del = el("button", "danger", "Delete"); del.type = "button";
      del.addEventListener("click", function () { deleteEvent(e); });
      acts.appendChild(edit); acts.appendChild(del);
      card.appendChild(acts);

      host.appendChild(card);
    });
  }

  function drawLookAlikes() {
    var host = byId("lookalike-warn");
    clear(host);
    (state.lookAlikes || []).forEach(function (la) {
      host.appendChild(warn("Look-alike names: " + la.names.join("  /  ") + ". Rename one if they are the same event, or ignore this if they are different.", null));
    });
  }

  function fillEventForm(e) {
    editingId = e.id;
    byId("event-form-title").textContent = "Edit " + e.name;
    byId("e-id").value = e.id;
    byId("e-name").value = e.name;
    byId("e-region").value = e.region;
    byId("e-kind").value = e.kind;
    byId("e-start").value = e.start;
    byId("e-end").value = e.end;
    byId("e-uplift").value = e.upliftPct;
    byId("e-minstay").value = e.minStay;
    byId("e-note").value = e.note;
    byId("e-name").focus();
    show("calendar");
  }

  function resetEventForm() {
    editingId = "";
    byId("event-form").reset();
    byId("e-id").value = "";
    byId("event-form-title").textContent = "Add an event";
  }

  byId("e-cancel").addEventListener("click", resetEventForm);

  byId("event-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var body = {
      name: byId("e-name").value,
      region: byId("e-region").value,
      kind: byId("e-kind").value,
      start: byId("e-start").value,
      end: byId("e-end").value,
      upliftPct: parseInt(byId("e-uplift").value || "0", 10),
      minStay: parseInt(byId("e-minstay").value || "0", 10),
      note: byId("e-note").value
    };
    if (editingId) body.id = editingId;
    api("PUT", "api/event", body).then(function () {
      resetEventForm();
      return loadState();
    }).then(function () {
      staleSuggest();
      flash("Saved.", "ok");
    }).catch(fail);
  });

  function deleteEvent(e) {
    api("DELETE", "api/event" + query({ id: e.id })).then(function () {
      if (editingId === e.id) resetEventForm();
      return loadState();
    }).then(function () { staleSuggest(); flash("Deleted “" + e.name + "”.", "ok"); }).catch(fail);
  }

  /* ---------- settings ---------- */

  var DOW = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];

  function fillSettings(s) {
    byId("st-property").value = s.property || "";
    byId("st-currency").value = s.currency || "";
    byId("st-base").value = s.baseRate ? toInput(s.baseRate) : "";
    byId("st-round").value = s.roundStep ? toInput(s.roundStep) : "";
    byId("st-wkuplift").value = s.weekendUpliftPct || 0;
    byId("st-lwuplift").value = s.longWeekendUpliftPct || 0;
    byId("st-lwdays").value = s.longWeekendMinDays || 3;
    byId("st-minstay").value = s.defaultMinStay || 1;

    var host = byId("weekend-days");
    clear(host);
    var set = {};
    (s.weekendDays || []).forEach(function (d) { set[d] = true; });
    DOW.forEach(function (name, i) {
      var lab = el("label");
      var cb = document.createElement("input");
      cb.type = "checkbox"; cb.value = String(i); cb.checked = !!set[i];
      cb.className = "wkday";
      lab.appendChild(cb);
      lab.appendChild(document.createTextNode(" " + name));
      host.appendChild(lab);
    });
  }

  function weekendDays() {
    var out = [];
    Array.prototype.forEach.call(document.querySelectorAll(".wkday"), function (cb) {
      if (cb.checked) out.push(parseInt(cb.value, 10));
    });
    return out;
  }

  function saveSettings() {
    var body = {
      property: byId("st-property").value,
      currency: byId("st-currency").value,
      baseRate: byId("st-base").value,
      roundStep: byId("st-round").value,
      weekendDays: weekendDays(),
      weekendUpliftPct: parseInt(byId("st-wkuplift").value || "0", 10),
      longWeekendUpliftPct: parseInt(byId("st-lwuplift").value || "0", 10),
      longWeekendMinDays: parseInt(byId("st-lwdays").value || "3", 10),
      defaultMinStay: parseInt(byId("st-minstay").value || "1", 10)
    };
    api("PUT", "api/settings", body).then(function (s) {
      state = s;
      fillSettings(s.settings);
      staleSuggest();
      flash("Settings saved.", "ok");
    }).catch(fail);
  }

  byId("settings-save").addEventListener("click", saveSettings);
  byId("settings-reset").addEventListener("click", function () {
    if (state) fillSettings(state.defaults);
    flash("Defaults filled in — press Save settings to keep them.", null);
  });

  // When the base rate, rules or calendar change, any plan on screen is stale.
  function staleSuggest() {
    clear(byId("suggest-head"));
    var body = byId("suggest-body");
    clear(body);
    body.appendChild(el("p", "empty", "Settings or calendar changed — press Suggest rates to work the nights out again."));
  }

  /* ---------- data: import ---------- */

  byId("import-run").addEventListener("click", function () {
    var file = byId("import-file").files[0];
    if (!file) { flash("Choose a CSV file first.", "bad"); return; }
    var mode = byId("import-mode").value;
    file.text().then(function (text) {
      return fetch("api/calendar.csv" + query({ mode: mode }), {
        method: "POST", headers: { "Content-Type": "text/csv" }, body: text
      }).then(function (res) {
        return res.json().then(function (p) {
          if (!res.ok) throw new Error((p && p.error) || ("the tool returned " + res.status));
          return p;
        });
      });
    }).then(function (report) {
      drawImportReport(report);
      return loadState();
    }).then(staleSuggest).catch(fail);
  });

  function drawImportReport(r) {
    var host = byId("import-report");
    clear(host);
    host.appendChild(el("p", null, "Imported " + r.imported + " event(s) (" + r.mode + "). Calendar now holds " + r.events + "."));
    if (r.warnings && r.warnings.length) {
      var ul = el("ul", "warn-list");
      r.warnings.forEach(function (wmsg) { ul.appendChild(el("li", null, wmsg)); });
      host.appendChild(ul);
    }
    flash("Import done.", "ok");
  }

  /* ---------- go ---------- */

  loadState().catch(fail);
})();
