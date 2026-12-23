"use strict";
const API = ((window.SAQBOL_CONFIG && window.SAQBOL_CONFIG.apiBase) || "").replace(/\/$/, "");
const $ = (id) => document.getElementById(id);

const VERDICT = { fraud: "Мошенничество", suspicious: "Подозрительно", safe: "Похоже на безопасное" };
const CATEGORY = {
  fake_bank: "Фальшивый банк / «служба безопасности»",
  fake_government: "Поддельный госорган, штраф, суд",
  relative_in_trouble: "«Родственник» просит деньги",
  prize_or_bonus: "Выигрыш, приз, бонус",
  parcel_delivery: "Посылка / доставка",
  investment: "Лёгкий заработок, инвестиции",
  job_offer: "Фальшивая работа",
  phishing_link: "Фишинговая ссылка",
  other_fraud: "Другой вид мошенничества",
  legitimate: "Обычное сообщение",
};
const LANG = { kk: "қазақша", ru: "русский", en: "English" };

const EXAMPLES = [
  "Здравствуйте, это служба безопасности банка. На вас оформляют кредит. Чтобы отменить, срочно сообщите код из SMS, который придёт сейчас.",
  "Апа, бұл мен, жаңа нөмірден жазып тұрмын. Шұғыл 30 000 теңге аударып жіберші, кейін түсіндіремін. +7 701 555 44 33",
  "KAZPOST: your parcel is on hold because of an incomplete address. Update your details within 24 hours: kazpost-track.online",
  "Ваш код для входа в Kaspi.kz: 4821. Никому не сообщайте этот код, даже сотрудникам банка.",
];

// text-only rendering helpers (model output is never inserted as HTML)
function li(text) {
  const el = document.createElement("li");
  el.textContent = text;
  return el;
}
function fill(list, items, empty) {
  list.replaceChildren(...(items.length ? items.map(li) : [li(empty)]));
}

document.querySelectorAll(".tab").forEach((b) =>
  b.addEventListener("click", () => {
    document.querySelectorAll(".tab").forEach((x) => x.classList.toggle("active", x === b));
    document.querySelectorAll(".panel").forEach((p) => p.classList.toggle("active", p.id === b.dataset.tab));
    if (b.dataset.tab === "stats") loadStats();
  })
);
function openTab(name) {
  document.querySelector(`.tab[data-tab="${name}"]`).click();
}
document.querySelectorAll("[data-ex]").forEach((b) =>
  b.addEventListener("click", () => { $("text").value = EXAMPLES[Number(b.dataset.ex)]; $("text").focus(); })
);

async function api(path, opts = {}) {
  const r = await fetch(API + path, { headers: { "Content-Type": "application/json" }, ...opts });
  const body = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(body.error || `Ошибка ${r.status}`);
  return body;
}

api("/v1/config").then((c) => ($("modelInfo").textContent = `модель ${c.model}`)).catch(() => {});

let currentId = null;
function setStatus(msg, err = false) {
  $("status").textContent = msg;
  $("status").classList.toggle("hidden", !msg);
  $("status").classList.toggle("err", err);
}

$("go").addEventListener("click", async () => {
  const text = $("text").value.trim();
  if (!text) return setStatus("Вставьте текст сообщения.", true);
  $("go").disabled = true;
  $("result").classList.add("hidden");
  setStatus("Проверяем…");
  try {
    const c = await api("/v1/check", { method: "POST", body: JSON.stringify({ text }) });
    currentId = c.id;
    setStatus(c.cached ? "Это сообщение уже проверяли — результат из кэша (без запроса к ИИ)." : "");
    render(c.result);
  } catch (e) {
    setStatus(e.message, true);
  } finally {
    $("go").disabled = false;
  }
});

function render(r) {
  $("result").classList.remove("hidden");
  $("banner").className = "banner " + r.verdict;
  $("verdict").textContent = VERDICT[r.verdict] || r.verdict;
  $("category").textContent = CATEGORY[r.category] || r.category;
  $("risk").textContent = r.risk;
  $("meterFill").style.width = r.risk + "%";
  $("explanation").textContent = r.explanation;
  $("advice").textContent = r.advice;
  $("note").textContent = r.note || "";
  $("note").classList.toggle("hidden", !r.note);
  fill($("flags"), r.red_flags || [], "—");
  $("ruleScore").textContent = `(оценка правил: ${r.rule_score})`;
  const sig = (r.signals || []).map((s) => `${s.label} (+${s.weight})`);
  fill($("signals"), sig, "Правила ничего не нашли");
  $("masked").textContent = r.masked_text;
  const ai = r.ai_score != null ? `ИИ: ${r.ai_score}` : "ИИ: —";
  $("meta").textContent = `Режим: ${r.mode === "hybrid" ? "правила + ИИ" : "только правила"} · ${ai} · правила: ${r.rule_score} · язык: ${LANG[r.language] || r.language} · скрыто данных: ${r.masked_items} · ${r.latency_ms} мс`;
  showSmsPhone($("text").value);
  $("fbDone").classList.add("hidden");
  document.querySelectorAll("[data-fb]").forEach((b) => (b.disabled = false));
}

document.querySelectorAll("[data-fb]").forEach((b) =>
  b.addEventListener("click", async () => {
    if (!currentId) return;
    document.querySelectorAll("[data-fb]").forEach((x) => (x.disabled = true));
    try {
      await api(`/v1/feedback/${encodeURIComponent(currentId)}`, { method: "POST", body: JSON.stringify({ correct: b.dataset.fb === "true" }) });
      $("fbDone").classList.remove("hidden");
    } catch (e) { setStatus(e.message, true); }
  })
);

$("reloadStats").addEventListener("click", loadStats);

function bars(title, st, prefix, labels) {
  const entries = Object.entries(st).filter(([k]) => k.startsWith(prefix)).map(([k, v]) => [k.slice(prefix.length), v]).sort((a, b) => b[1] - a[1]);
  const max = Math.max(1, ...entries.map((e) => e[1]));
  const box = document.createElement("div");
  box.className = "stat";
  const h = document.createElement("h4");
  h.textContent = title;
  box.append(h);
  if (!entries.length) box.append("—");
  for (const [k, v] of entries) {
    const row = document.createElement("div");
    row.className = "bar";
    const name = document.createElement("span");
    name.textContent = labels[k] || k;
    const num = document.createElement("span");
    num.textContent = v;
    const line = document.createElement("i");
    line.style.width = `${(v / max) * 100}%`;
    row.append(name, num, line);
    box.append(row);
  }
  return box;
}

async function loadStats() {
  try {
    const st = await api("/v1/stats");
    const total = document.createElement("div");
    total.className = "stat";
    const h = document.createElement("h4");
    h.textContent = "Всего проверок";
    const big = document.createElement("div");
    big.className = "big";
    big.textContent = st.total || 0;
    const sub = document.createElement("div");
    sub.className = "hint";
    const ok = Object.entries(st).filter(([k]) => k.startsWith("feedback_correct")).reduce((a, [, v]) => a + v, 0);
    const bad = Object.entries(st).filter(([k]) => k.startsWith("feedback_wrong")).reduce((a, [, v]) => a + v, 0);
    sub.textContent = `из кэша: ${st.cache_hits || 0} · отзывы: ${ok} верно / ${bad} неверно`;
    total.append(h, big, sub);
    $("statsBody").replaceChildren(
      total,
      bars("Вердикты", st, "verdict_", VERDICT),
      bars("Виды мошенничества", st, "category_", CATEGORY),
      bars("Языки", st, "lang_", LANG),
      phoneStats(st),
    );
  } catch (e) {
    $("statsBody").textContent = e.message;
  }
}

// ---- phone number check ------------------------------------------------
const PHONE_VERDICT = { fraud: "Мошенник", suspicious: "Осторожно", unknown: "Жалоб нет" };
const PHONE_EXAMPLES = ["+7 701 555 44 33", "+7 916 123 45 67", "+998 90 123 45 67", "1414", "+7 747 123 00 99"];
// Same formats as the server parser: +7 / 8 / 7 followed by 10 digits, with separators.
const PHONE_RE = /(?:\+7|\b8|\b7)[\s\-()]*\d{3}[\s\-()]*\d{3}[\s\-]*\d{2}[\s\-]*\d{2}\b|\+\d{1,3}[\s\-()]*(?:\d[\s\-()]*){7,12}\d/;

function plural(n) {
  const a = n % 10, b = n % 100;
  if (a === 1 && b !== 11) return "жалоба";
  if (a >= 2 && a <= 4 && (b < 12 || b > 14)) return "жалобы";
  return "жалоб";
}
function setPhoneStatus(msg, err = false) {
  $("phoneStatus").textContent = msg;
  $("phoneStatus").classList.toggle("hidden", !msg);
  $("phoneStatus").classList.toggle("err", err);
}

document.querySelectorAll("[data-pex]").forEach((b) =>
  b.addEventListener("click", () => { $("phoneInput").value = PHONE_EXAMPLES[Number(b.dataset.pex)]; checkPhone(); })
);
$("phoneGo").addEventListener("click", () => checkPhone());
$("phoneInput").addEventListener("keydown", (e) => { if (e.key === "Enter") checkPhone(); });

async function checkPhone() {
  const number = $("phoneInput").value.trim();
  if (!number) return setPhoneStatus("Введите номер телефона.", true);
  $("phoneGo").disabled = true;
  $("phoneResult").classList.add("hidden");
  setPhoneStatus("Проверяем…");
  try {
    const r = await api("/v1/phone/check", { method: "POST", body: JSON.stringify({ number }) });
    setPhoneStatus("");
    renderPhone(r);
    $("phoneReport").disabled = r.number.kind === "short";
    $("phoneReported").classList.add("hidden");
  } catch (e) {
    setPhoneStatus(e.message, true);
  } finally {
    $("phoneGo").disabled = false;
  }
}

function renderPhone(r) {
  $("phoneResult").classList.remove("hidden");
  $("phoneBanner").className = "banner " + r.verdict;
  $("phoneVerdict").textContent = PHONE_VERDICT[r.verdict] || r.verdict;
  $("phoneKind").textContent = r.kind_label;
  $("phoneReports").textContent = r.reports;
  $("phoneReportsWord").textContent = plural(r.reports);
  $("phoneDisplay").textContent = r.number.display;
  $("phoneExplanation").textContent = r.explanation;
  $("phoneAdvice").textContent = r.advice;
  const sig = (r.signals || []).map((s) => (s.weight ? `${s.label} (+${s.weight})` : s.label));
  fill($("phoneSignals"), sig, "Ничего подозрительного в самом номере нет");
}

$("phoneReport").addEventListener("click", async () => {
  const number = $("phoneInput").value.trim();
  if (!number) return;
  $("phoneReport").disabled = true;
  try {
    const out = await api("/v1/phone/report", { method: "POST", body: JSON.stringify({ number }) });
    renderPhone(out.result);
    $("phoneReported").textContent = out.added ? "Спасибо, жалоба учтена." : "Вы уже жаловались на этот номер.";
    $("phoneReported").classList.remove("hidden");
  } catch (e) {
    setPhoneStatus(e.message, true);
    $("phoneReport").disabled = false;
  }
});

// A number inside a checked SMS: offer to check it in one click.
let smsPhone = "";
function showSmsPhone(text) {
  const m = (text || "").match(PHONE_RE);
  smsPhone = m ? m[0].trim() : "";
  $("smsPhone").classList.toggle("hidden", !smsPhone);
  if (!smsPhone) return;
  const d = smsPhone.replace(/\D/g, "");
  $("smsPhoneNum").textContent = `…${d.slice(-4, -2)} ${d.slice(-2)}`;
}
$("smsPhoneCheck").addEventListener("click", () => {
  if (!smsPhone) return;
  $("phoneInput").value = smsPhone;
  openTab("phone");
  checkPhone();
});

function phoneStats(st) {
  const box = document.createElement("div");
  box.className = "stat";
  const h = document.createElement("h4");
  h.textContent = "Проверки номеров";
  const big = document.createElement("div");
  big.className = "big";
  big.textContent = st.phone_checks || 0;
  const sub = document.createElement("div");
  sub.className = "hint";
  sub.textContent = `жалоб на номера: ${st.phone_reports || 0}`;
  box.append(h, big, sub);
  return box;
}
