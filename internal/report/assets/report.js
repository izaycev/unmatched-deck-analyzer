// Отчёт umatch: графики (plotly.js), таблицы с поиском и фильтрами.
// Все строки из данных вставляются через textContent — никакого innerHTML с данными.
(function () {
  "use strict";
  var D = JSON.parse(document.getElementById("data").textContent);
  var C = D.decks;
  var N = C.id.length;
  var M = D.meta;

  // ---------- утилиты ----------
  function el(tag, attrs) {
    var e = document.createElement(tag);
    if (attrs) {
      for (var k in attrs) {
        if (k === "text") e.textContent = attrs[k];
        else if (k === "cls") e.className = attrs[k];
        else e.setAttribute(k, attrs[k]);
      }
    }
    for (var i = 2; i < arguments.length; i++) {
      var c = arguments[i];
      if (c == null) continue;
      e.appendChild(typeof c === "string" ? document.createTextNode(c) : c);
    }
    return e;
  }
  function isNum(v) { return v !== null && v !== undefined && !isNaN(v); }
  function fmt(v, d) {
    if (!isNum(v)) return "—";
    return Number(v).toLocaleString("ru-RU", { minimumFractionDigits: d || 0, maximumFractionDigits: d || 0 });
  }
  function plural(n, one, few, many) {
    var m10 = n % 10, m100 = n % 100;
    if (m10 === 1 && m100 !== 11) return one;
    if (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) return few;
    return many;
  }
  function likesText(n) { return fmt(n) + " " + plural(n, "лайк", "лайка", "лайков"); }
  function signed(v, d) { return isNum(v) ? (v > 0 ? "+" : "") + fmt(v, d) : "—"; }
  function pct(v) { return isNum(v) ? fmt(v * 100, 1) + "%" : "—"; }
  function url(i) { return M.baseURL + C.path[i]; }
  function deckLink(i) {
    var a = el("a", { href: url(i), target: "_blank", rel: "noopener", text: C.name[i] || C.id[i] });
    return a;
  }
  function css(name) { return getComputedStyle(document.querySelector(".viz-root")).getPropertyValue(name).trim(); }
  function theme() {
    return {
      fan: css("--series-1"), off: css("--series-2"), ink: css("--text-primary"), ink2: css("--text-secondary"),
      muted: css("--text-muted"), grid: css("--grid"), axis: css("--axis"), surface: css("--surface-1")
    };
  }
  function layout(t, extra) {
    var base = {
      paper_bgcolor: "rgba(0,0,0,0)", plot_bgcolor: "rgba(0,0,0,0)",
      font: { family: 'system-ui, -apple-system, "Segoe UI", Roboto, sans-serif', size: 12, color: t.ink2 },
      margin: { l: 56, r: 16, t: 28, b: 48 },
      hoverlabel: { bgcolor: t.surface, bordercolor: t.grid, font: { color: t.ink, size: 12 } },
      xaxis: { gridcolor: t.grid, linecolor: t.axis, zerolinecolor: t.axis, tickcolor: t.axis, automargin: true },
      yaxis: { gridcolor: t.grid, linecolor: t.axis, zerolinecolor: t.axis, tickcolor: t.axis, automargin: true },
      showlegend: false
    };
    for (var k in extra) {
      if (typeof extra[k] === "object" && !Array.isArray(extra[k]) && base[k]) {
        for (var kk in extra[k]) base[k][kk] = extra[k][kk];
      } else base[k] = extra[k];
    }
    return base;
  }
  var CONFIG = { displaylogo: false, responsive: true, modeBarButtonsToRemove: ["lasso2d", "select2d", "autoScale2d"] };
  function plot(id, traces, lay) { return Plotly.react(document.getElementById(id), traces, lay, CONFIG); }

  // ---------- обзор ----------
  function renderTiles() {
    var tiles = [
      ["Колод всего", M.decks], ["Фанатских", M.fan], ["Авторов", M.authors],
      ["Языков", M.languages], ["Официальных колод", M.official], ["Эталон для сравнения", M.baseline]
    ];
    var box = document.getElementById("tiles");
    tiles.forEach(function (t) {
      box.appendChild(el("div", { cls: "tile" }, el("div", { cls: "label", text: t[0] }), el("div", { cls: "value", text: fmt(t[1]) })));
    });
    document.getElementById("subtitle").textContent =
      "Анализ от " + M.analyzed + " · отчёт создан " + M.generated + " · источник: unmatched.cards";
  }
  function renderLangs(t) {
    var top = D.langs.slice(0, 12);
    var rest = D.langs.slice(12).reduce(function (s, x) { return s + x[1]; }, 0);
    if (rest > 0) top.push(["другие", rest]);
    var names = { en: "английский", ru: "русский", uk: "украинский", es: "испанский", fr: "французский", de: "немецкий",
      pt: "португальский", it: "итальянский", nl: "нидерландский", pl: "польский", hu: "венгерский", ja: "японский",
      ko: "корейский", zh: "китайский", el: "греческий", und: "не определён" };
    top.reverse();
    var y = top.map(function (x) { return names[x[0]] || x[0]; });
    var x = top.map(function (x) { return x[1]; });
    plot("chart-langs", [{
      type: "bar", orientation: "h", x: x, y: y, marker: { color: t.fan }, width: 0.6,
      text: x.map(function (v) { return fmt(v); }), textposition: "outside", textfont: { color: t.ink2 }, cliponaxis: false,
      hovertemplate: "<b>%{x:,}</b> колод<br>%{y}<extra></extra>"
    }], layout(t, { margin: { l: 110, r: 60, t: 8, b: 32 }, height: Math.max(220, 28 * y.length + 40), xaxis: { title: "" } }));
  }

  // ---------- распределения ----------
  function renderHists(t) {
    var box = document.getElementById("hists");
    D.hists.forEach(function (h, k) {
      var id = "hist-" + k;
      if (!document.getElementById(id)) {
        box.appendChild(el("div", {}, el("h3", { text: h.label }), el("div", { cls: "chart", id: id, role: "img", "aria-label": h.label })));
      }
      plot(id, [
        { type: "bar", name: "Фанатские", x: h.x, y: h.fan, customdata: h.labels, marker: { color: t.fan },
          hovertemplate: "<b>%{y:.1f}%</b> фанатских<br>%{customdata}<extra></extra>" },
        { type: "bar", name: "Официальные", x: h.x, y: h.off, customdata: h.labels, marker: { color: t.off },
          hovertemplate: "<b>%{y:.1f}%</b> официальных<br>%{customdata}<extra></extra>" }
      ], layout(t, { barmode: "group", bargap: 0.2, bargroupgap: 0.06, height: 250, margin: { l: 44, r: 8, t: 8, b: 36 },
        yaxis: { ticksuffix: "%", rangemode: "tozero" }, xaxis: { type: "linear" } }));
    });
    var tb = document.getElementById("hist-table");
    if (!tb.firstChild) {
      tb.appendChild(el("thead", {}, el("tr", {}, el("th", { text: "Метрика" }),
        el("th", { cls: "n", text: "Фанатские: медиана" }), el("th", { cls: "n", text: "10–90%" }),
        el("th", { cls: "n", text: "Официальные: медиана" }), el("th", { cls: "n", text: "10–90%" }), el("th", { cls: "n", text: "Колод (фан. / офиц.)" }))));
      var body = el("tbody");
      D.hists.forEach(function (h) {
        body.appendChild(el("tr", {}, el("td", { text: h.label }), el("td", { cls: "n", text: fmt(h.fanMed, 2) }),
          el("td", { cls: "n", text: fmt(h.fanP10, 2) + " – " + fmt(h.fanP90, 2) }), el("td", { cls: "n", text: fmt(h.offMed, 2) }),
          el("td", { cls: "n", text: fmt(h.offP10, 2) + " – " + fmt(h.offP90, 2) }), el("td", { cls: "n", text: fmt(h.fanN) + " / " + fmt(h.offN) })));
      });
      tb.appendChild(body);
    }
  }

  // ---------- рассеяние ----------
  function jitter(i) { var s = Math.sin(i * 12.9898) * 43758.5453; return (s - Math.floor(s) - 0.5) * 0.6; }
  // Оси по основной массе колод (0,5–99,5%) и всем официальным: иначе одна колода
  // со средней атакой 100 сжимает остальные точки в полосу у нуля.
  function robustRange(all, must) {
    var v = all.slice().sort(function (a, b) { return a - b; });
    var q = function (p) { return v[Math.min(v.length - 1, Math.max(0, Math.round(p * (v.length - 1))))]; };
    var lo = q(0.005), hi = q(0.995);
    must.forEach(function (x) { lo = Math.min(lo, x); hi = Math.max(hi, x); });
    var pad = (hi - lo) * 0.04 || 1;
    return [lo - pad, hi + pad];
  }
  function renderScatter(t) {
    var idx = [], hpAll = [], atkAll = [], hpOff = [], atkOff = [];
    for (var i = 0; i < N; i++) {
      if (!isNum(C.hp[i]) || !isNum(C.atk[i])) continue;
      idx.push(i); hpAll.push(C.hp[i]); atkAll.push(C.atk[i]);
      if (C.off[i]) { hpOff.push(C.hp[i]); atkOff.push(C.atk[i]); }
    }
    var xr = robustRange(hpAll, hpOff), yr = robustRange(atkAll, atkOff);
    var inset = function (r) { return (r[1] - r[0]) * 0.01; };
    var fan = { x: [], y: [], text: [], cd: [] }, off = { x: [], y: [], text: [], cd: [] };
    var clip = { x: [], y: [], text: [], cd: [], sym: [] };
    idx.forEach(function (i) {
      var x = C.off[i] ? C.hp[i] : C.hp[i] + jitter(i), y = C.atk[i], sym = "";
      if (y > yr[1]) { y = yr[1] - inset(yr); sym = "triangle-up"; }
      else if (y < yr[0]) { y = yr[0] + inset(yr); sym = "triangle-down"; }
      if (x > xr[1]) { x = xr[1] - inset(xr); sym = sym || "triangle-right"; }
      else if (x < xr[0]) { x = xr[0] + inset(xr); sym = sym || "triangle-left"; }
      var s = sym ? clip : (C.off[i] ? off : fan);
      s.x.push(x); s.y.push(y);
      s.text.push((C.name[i] || C.id[i]) + (C.author[i] && !C.off[i] ? " · " + C.author[i] : ""));
      s.cd.push([C.hp[i], signed(C.str[i], 2), C.likes[i], fmt(C.atk[i], 2)]);
      if (sym) clip.sym.push(sym);
    });
    var hover = "<b>%{text}</b><br>Здоровье: %{customdata[0]}<br>Средняя атака: %{customdata[3]}<br>Оценка силы: %{customdata[1]}<br>Лайков: %{customdata[2]}";
    var traces = [
      { type: "scattergl", mode: "markers", name: "Фанатские", x: fan.x, y: fan.y, text: fan.text, customdata: fan.cd,
        marker: { color: t.fan, size: 6, opacity: 0.45 }, hovertemplate: hover + "<extra>фанатская</extra>" },
      { type: "scatter", mode: "markers", name: "Официальные", x: off.x, y: off.y, text: off.text, customdata: off.cd,
        marker: { color: t.off, size: 10, line: { color: t.surface, width: 2 } }, hovertemplate: hover + "<extra>официальная</extra>" }
    ];
    if (clip.x.length) {
      traces.push({ type: "scatter", mode: "markers", name: "За пределами осей", x: clip.x, y: clip.y, text: clip.text, customdata: clip.cd,
        marker: { color: t.fan, size: 10, symbol: clip.sym, line: { color: t.surface, width: 1 } },
        hovertemplate: hover + "<extra>за пределами осей</extra>" });
    }
    plot("chart-scatter", traces, layout(t, { height: 560, hovermode: "closest", hoverdistance: 12,
      xaxis: { title: { text: "Здоровье героя" }, range: xr }, yaxis: { title: { text: "Средняя атака" }, range: yr } }));
    var note = document.getElementById("scatter-clip");
    note.textContent = clip.x.length ? fmt(clip.x.length) + " " + plural(clip.x.length, "колода", "колоды", "колод") +
      " с крайними значениями не " + plural(clip.x.length, "помещается", "помещаются", "помещаются") +
      " в оси: они прижаты к краю графика и показаны треугольниками, точные значения — в подсказке." : "";
  }

  // ---------- проверка ----------
  function renderValidation(t) {
    var lead = document.getElementById("validation-lead");
    if (isNum(M.rho) && M.rhoN >= 5) {
      lead.textContent = "Для " + M.rhoN + " официальных героев на сайте есть реальные доли побед (партии, записанные игроками). " +
        "Связь оценки силы с долей побед: ρ = " + signed(M.rho, 2) + " (Спирмен), r = " + signed(M.r, 2) + " (Пирсон). " +
        "1 — идеальное совпадение порядка, 0 — никакой связи. Поэтому оценку стоит воспринимать как грубый фильтр, а не как вердикт.";
    } else {
      lead.textContent = "Статистики партий официальных героев нет — запустите «umatch official», затем «umatch analyze».";
    }
    var x = [], y = [], text = [], rows = [];
    for (var i = 0; i < N; i++) {
      if (!C.off[i] || !C.base[i]) continue;
      rows.push(i);
      if (isNum(C.win[i]) && isNum(C.str[i])) { x.push(C.str[i]); y.push(C.win[i] * 100); text.push(C.name[i]); }
    }
    plot("chart-validation", [{ type: "scatter", mode: "markers", x: x, y: y, text: text,
      marker: { color: t.off, size: 10, line: { color: t.surface, width: 2 } },
      hovertemplate: "<b>%{text}</b><br>Доля побед: %{y:.1f}%<br>Оценка силы: %{x:+.2f}<extra></extra>" }],
      layout(t, { height: 380, hovermode: "closest", xaxis: { title: { text: "Оценка силы (эвристика)" }, zeroline: true },
        yaxis: { title: { text: "Доля побед, %" }, ticksuffix: "%" } }));

    var ct = document.getElementById("corr-table");
    if (!ct.firstChild) {
      ct.appendChild(el("thead", {}, el("tr", {}, el("th", { text: "Метрика" }), el("th", { cls: "n", text: "Связь с победами" }), el("th", { cls: "n", text: "Вес" }))));
      var b = el("tbody");
      D.corr.slice(0, 25).forEach(function (c) {
        b.appendChild(el("tr", {}, el("td", { text: c.label }), el("td", { cls: "n", text: signed(c.rho, 2) }), el("td", { cls: "n", text: isNum(c.w) ? signed(c.w, 1) : "—" })));
      });
      ct.appendChild(b);
      var ot = document.getElementById("official-table");
      rows.sort(function (a, b) { return (C.win[b] || 0) - (C.win[a] || 0); });
      ot.appendChild(el("thead", {}, el("tr", {}, el("th", { text: "Герой" }), el("th", { cls: "n", text: "Доля побед" }), el("th", { cls: "n", text: "Партий" }), el("th", { cls: "n", text: "Оценка силы" }))));
      var ob = el("tbody");
      rows.forEach(function (i) {
        ob.appendChild(el("tr", {}, el("td", {}, deckLink(i)), el("td", { cls: "n", text: pct(C.win[i]) }), el("td", { cls: "n", text: fmt(C.games[i]) }), el("td", { cls: "n", text: signed(C.str[i], 2) })));
      });
      ot.appendChild(ob);
    }
  }

  // ---------- топ по рейтингу ----------
  function renderTop() {
    document.getElementById("top-lead").textContent =
      "Рейтинг — лайки в год, сглаженные к среднему по базе (" + fmt(M.priorRate, 2) + " лайка в год): как будто у каждой колоды " +
      "есть ещё год со средним темпом. Поэтому колода с 3 лайками за неделю не обгоняет колоду со 100 лайками за 3 года. " +
      "В топе — колоды, у которых не меньше " + M.minLikes + " лайков.";
    var tb = document.getElementById("top-table");
    tb.appendChild(el("thead", {}, el("tr", {}, el("th", { cls: "n", text: "#" }), el("th", { text: "Колода" }), el("th", { text: "Автор" }),
      el("th", { cls: "n", text: "Рейтинг" }), el("th", { cls: "n", text: "Лайков" }), el("th", { cls: "n", text: "Лайков в год" }),
      el("th", { cls: "n", text: "Оценка силы" }), el("th", { text: "Похожа на" }))));
    var b = el("tbody");
    D.topRating.forEach(function (i, k) {
      b.appendChild(el("tr", {}, el("td", { cls: "n", text: String(k + 1) }), el("td", {}, deckLink(i)), el("td", { text: C.author[i] }),
        el("td", { cls: "n", text: fmt(C.rating[i], 1) }), el("td", { cls: "n", text: fmt(C.likes[i]) }), el("td", { cls: "n", text: fmt(C.lpy[i], 1) }),
        el("td", { cls: "n", text: signed(C.str[i], 2) }), el("td", { text: C.near[i] || "—" })));
    });
    tb.appendChild(b);
  }

  // ---------- несбалансированные ----------
  // Та же доля у официальных героев: один выброс бывает и у них, важнее число выбросов.
  function outRatesText() {
    if (!M.baseline || !M.fan || !M.baseOut) return "";
    var p = function (n, of) { return Math.round(100 * n / of) + "%"; };
    return " Для сравнения, по тем же правилам хотя бы один выброс есть у " + p(M.fanOut[0], M.fan) +
      " фанатских колод и у " + p(M.baseOut[0], M.baseline) + " официальных героев, два и больше — у " +
      p(M.fanOut[1], M.fan) + " и " + p(M.baseOut[1], M.baseline) + ", три и больше — у " +
      p(M.fanOut[2], M.fan) + " и " + p(M.baseOut[2], M.baseline) +
      ". Поэтому смотрите в первую очередь колоды с несколькими выбросами.";
  }

  var unbShown = 0;
  function renderUnbalanced(more) {
    document.getElementById("unbalanced-lead").textContent =
      "Фанатские колоды, у которых хотя бы одна метрика сильно отличается от официальных героев (|z| > 2). " +
      "Всего таких " + fmt(M.unbalanced) + ", здесь — первые " + D.unbalanced.length + " по числу и силе отклонений. " +
      "Это кандидаты на проверку, а не приговор: необычная колода не обязательно сильная." +
      outRatesText();
    var list = document.getElementById("unbalanced-list");
    var next = Math.min(D.unbalanced.length, unbShown + (more ? 50 : 30));
    for (var k = unbShown; k < next; k++) {
      var u = D.unbalanced[k], i = u.i;
      var ul = el("ul");
      u.reasons.forEach(function (r) { ul.appendChild(el("li", { text: r })); });
      list.appendChild(el("li", {}, el("div", { cls: "head" }, deckLink(i), " · " + (C.author[i] || "—"),
        el("span", { cls: "tag", text: "сила " + signed(C.str[i], 2) }), el("span", { cls: "tag", text: likesText(C.likes[i]) })), ul));
    }
    unbShown = next;
    document.getElementById("unbalanced-more").hidden = unbShown >= D.unbalanced.length;
  }

  // ---------- версии героя ----------
  var groupIdx = 0;
  function fillGroups(filter) {
    var sel = document.getElementById("group-select");
    sel.textContent = "";
    var q = (filter || "").toLowerCase();
    D.groups.forEach(function (g, k) {
      if (q && g.name.toLowerCase().indexOf(q) < 0) return;
      sel.appendChild(el("option", { value: String(k), text: g.name + " — " + g.m.length + (g.off >= 0 ? " + официальный" : "") }));
    });
    if (sel.options.length) { groupIdx = Number(sel.options[0].value); sel.value = String(groupIdx); }
  }
  function renderVersions(t) {
    var g = D.groups[groupIdx];
    var tb = document.getElementById("versions-table");
    tb.textContent = "";
    if (!g) { plot("chart-versions", [], layout(t, { height: 120 })); return; }
    var members = g.m.slice().sort(function (a, b) { return (C.str[b] || -9) - (C.str[a] || -9); });
    var y = members.map(function (i) { return (C.name[i] || C.id[i]) + " · " + (C.author[i] || "?") + " · " + C.id[i]; });
    var x = members.map(function (i) { return C.str[i]; });
    var shapes = [], ann = [];
    if (g.off >= 0 && isNum(C.str[g.off])) {
      shapes.push({ type: "line", x0: C.str[g.off], x1: C.str[g.off], yref: "paper", y0: 0, y1: 1, line: { color: t.off, width: 2 } });
      ann.push({ x: C.str[g.off], yref: "paper", y: 1, yanchor: "bottom", text: "официальный: " + signed(C.str[g.off], 2), showarrow: false, font: { color: t.ink2, size: 11 } });
    }
    y.reverse(); x.reverse();
    var ext = 0.5;
    x.concat(g.off >= 0 ? [C.str[g.off]] : []).forEach(function (v) { if (isNum(v)) ext = Math.max(ext, Math.abs(v) * 1.15); });
    plot("chart-versions", [{ type: "bar", orientation: "h", x: x, y: y, marker: { color: t.fan }, width: 0.5,
      hovertemplate: "<b>%{x:+.2f}</b> оценка силы<br>%{y}<extra></extra>" }],
      layout(t, { height: 34 * y.length + 110, margin: { l: 260, r: 20, t: 28, b: 44 }, shapes: shapes, annotations: ann,
        xaxis: { title: { text: "Оценка силы (эвристика): 0 — средний официальный герой" }, zeroline: true, range: [-ext, ext] } }));

    var cols = ["Колода", "Автор", "Здоровье", "Движение", "Дальний", "Помощники", "Ср. атака", "Ср. защита", "Карт", "Сила", "Лайков", "Обновлена", "Выбросы"];
    var hr = el("tr");
    cols.forEach(function (c, k) { hr.appendChild(el("th", { cls: k >= 2 && k !== 4 && k !== 5 && k !== 11 && k !== 12 ? "n" : "", text: c })); });
    tb.appendChild(el("thead", {}, hr));
    var b = el("tbody");
    var rows = (g.off >= 0 ? [g.off] : []).concat(members);
    rows.forEach(function (i) {
      var name = el("td", {}, deckLink(i));
      if (C.off[i]) name.appendChild(el("span", { cls: "tag", text: "официальный" }));
      b.appendChild(el("tr", {}, name, el("td", { text: C.author[i] || "—" }), el("td", { cls: "n", text: fmt(C.hp[i]) }),
        el("td", { cls: "n", text: fmt(C.mv[i]) }), el("td", { text: C.rng[i] ? "да" : "нет" }), el("td", { text: C.sk[i] || "—" }),
        el("td", { cls: "n", text: fmt(C.atk[i], 2) }), el("td", { cls: "n", text: fmt(C.def[i], 2) }), el("td", { cls: "n", text: fmt(C.cards[i]) }),
        el("td", { cls: "n", text: signed(C.str[i], 2) }), el("td", { cls: "n", text: fmt(C.likes[i]) }), el("td", { text: C.upd[i] || "—" }),
        el("td", { cls: "why", text: C.why[i] || "—" })));
    });
    tb.appendChild(b);
  }

  // ---------- все колоды ----------
  var ALL_COLS = [
    { key: "name", title: "Колода" }, { key: "author", title: "Автор" }, { key: "lang", title: "Язык" },
    { key: "likes", title: "Лайков", n: 0 }, { key: "rating", title: "Рейтинг", n: 1 }, { key: "str", title: "Сила", n: 2, sign: true },
    { key: "hp", title: "Здоровье", n: 0 }, { key: "mv", title: "Движение", n: 0 }, { key: "rng", title: "Дальний" },
    { key: "atk", title: "Ср. атака", n: 2 }, { key: "def", title: "Ср. защита", n: 2 }, { key: "cards", title: "Карт", n: 0 },
    { key: "near", title: "Похожа на" }, { key: "out", title: "Выбросы", n: 0 }, { key: "iss", title: "Проблемы", n: 0 },
    { key: "upd", title: "Обновлена" }
  ];
  var allState = { sort: "likes", dir: -1, page: 0, rows: [] };
  function applyFilters() {
    var q = document.getElementById("f-q").value.trim().toLowerCase();
    var src = document.getElementById("f-src").value;
    var lang = document.getElementById("f-lang").value;
    var likes = Number(document.getElementById("f-likes").value) || 0;
    var out = document.getElementById("f-out").checked;
    var iss = document.getElementById("f-iss").checked;
    var rows = [];
    for (var i = 0; i < N; i++) {
      if (src !== "" && String(C.off[i]) !== src) continue;
      if (lang && C.lang[i] !== lang) continue;
      if (C.likes[i] < likes) continue;
      if (out && !C.out[i]) continue;
      if (iss && !C.iss[i]) continue;
      if (q) {
        var hay = ((C.name[i] || "") + " " + (C.author[i] || "") + " " + (C.id[i] || "") + " " + (C.grp[i] || "") + " " + (C.near[i] || "")).toLowerCase();
        if (hay.indexOf(q) < 0) continue;
      }
      rows.push(i);
    }
    var key = allState.sort, dir = allState.dir;
    rows.sort(function (a, b) {
      var va = C[key][a], vb = C[key][b];
      var na = va === null || va === undefined || va === "", nb = vb === null || vb === undefined || vb === "";
      if (na !== nb) return na ? 1 : -1;
      if (typeof va === "string") return dir * va.localeCompare(vb, "ru");
      return dir * (va - vb);
    });
    allState.rows = rows;
    allState.page = 0;
    renderAll();
  }
  function renderAll() {
    var tb = document.getElementById("all-table");
    tb.textContent = "";
    var hr = el("tr");
    ALL_COLS.forEach(function (c) {
      var th = el("th", { cls: c.n !== undefined ? "n" : "", text: c.title, tabindex: "0", scope: "col" });
      if (allState.sort === c.key) th.setAttribute("aria-sort", allState.dir > 0 ? "ascending" : "descending");
      function sortBy() {
        if (allState.sort === c.key) allState.dir = -allState.dir;
        else { allState.sort = c.key; allState.dir = c.n !== undefined ? -1 : 1; }
        applyFilters();
      }
      th.addEventListener("click", sortBy);
      th.addEventListener("keydown", function (e) { if (e.key === "Enter") sortBy(); });
      hr.appendChild(th);
    });
    tb.appendChild(el("thead", {}, hr));
    var per = 50, rows = allState.rows, pages = Math.max(1, Math.ceil(rows.length / per));
    allState.page = Math.min(allState.page, pages - 1);
    var b = el("tbody");
    rows.slice(allState.page * per, allState.page * per + per).forEach(function (i) {
      var tr = el("tr");
      ALL_COLS.forEach(function (c) {
        var v = C[c.key][i], td;
        if (c.key === "name") {
          td = el("td", {}, deckLink(i));
          if (C.off[i]) td.appendChild(el("span", { cls: "tag", text: "официальная" }));
        } else if (c.key === "rng") td = el("td", { text: v ? "да" : "нет" });
        else if (c.key === "out") td = el("td", { cls: "n", text: v ? String(v) : "—", title: C.why[i] || "" });
        else if (c.n !== undefined) td = el("td", { cls: "n", text: c.sign ? signed(v, c.n) : fmt(v, c.n) });
        else td = el("td", { text: v || "—" });
        tr.appendChild(td);
      });
      b.appendChild(tr);
    });
    tb.appendChild(b);
    document.getElementById("all-count").textContent = "Найдено колод: " + fmt(rows.length) +
      ". Нажмите на заголовок столбца, чтобы отсортировать; наведите на число выбросов, чтобы увидеть причины.";
    var pager = document.getElementById("all-pager");
    pager.textContent = "";
    var prev = el("button", { type: "button", text: "← Назад" });
    var next = el("button", { type: "button", text: "Вперёд →" });
    prev.disabled = allState.page === 0;
    next.disabled = allState.page >= pages - 1;
    prev.addEventListener("click", function () { allState.page--; renderAll(); });
    next.addEventListener("click", function () { allState.page++; renderAll(); });
    pager.appendChild(prev);
    pager.appendChild(el("span", { text: "страница " + (allState.page + 1) + " из " + pages }));
    pager.appendChild(next);
  }

  // ---------- качество данных ----------
  function renderQuality() {
    var tb = document.getElementById("quality-table");
    tb.appendChild(el("thead", {}, el("tr", {}, el("th", { text: "Проблема" }), el("th", { text: "Код" }), el("th", { cls: "n", text: "Колод" }))));
    var b = el("tbody");
    D.issues.forEach(function (q) {
      b.appendChild(el("tr", {}, el("td", { text: q.label }), el("td", { cls: "muted", text: q.kind }), el("td", { cls: "n", text: fmt(q.decks) })));
    });
    tb.appendChild(b);
  }

  // ---------- запуск ----------
  function renderCharts() {
    var t = theme();
    renderLangs(t);
    renderHists(t);
    renderScatter(t);
    renderValidation(t);
    renderVersions(t);
  }
  renderTiles();
  renderTop();
  renderUnbalanced(false);
  renderQuality();
  document.getElementById("unbalanced-more").addEventListener("click", function () { renderUnbalanced(true); });

  var langSel = document.getElementById("f-lang");
  D.langs.forEach(function (l) { langSel.appendChild(el("option", { value: l[0], text: l[0] + " (" + fmt(l[1]) + ")" })); });
  ["f-q", "f-src", "f-lang", "f-likes", "f-out", "f-iss"].forEach(function (id) {
    document.getElementById(id).addEventListener("input", applyFilters);
  });
  fillGroups("");
  document.getElementById("group-select").addEventListener("change", function (e) { groupIdx = Number(e.target.value); renderVersions(theme()); });
  document.getElementById("group-search").addEventListener("input", function (e) { fillGroups(e.target.value); renderVersions(theme()); });

  applyFilters();
  renderCharts();
  if (window.matchMedia) {
    var mq = window.matchMedia("(prefers-color-scheme: dark)");
    if (mq.addEventListener) mq.addEventListener("change", renderCharts);
  }
})();
