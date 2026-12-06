/**
 * Jalali (Persian) calendar helpers + lightweight date picker.
 * Storage/API remain Gregorian YYYY-MM-DD; UI is always Shamsi.
 */
(function (global) {
  "use strict";

  const PERSIAN_DIGITS = "۰۱۲۳۴۵۶۷۸۹";
  const MONTHS = [
    "فروردین", "اردیبهشت", "خرداد", "تیر", "مرداد", "شهریور",
    "مهر", "آبان", "آذر", "دی", "بهمن", "اسفند",
  ];
  const WEEKDAYS = ["ش", "ی", "د", "س", "چ", "پ", "ج"];

  function toPersianDigits(str) {
    return String(str).replace(/\d/g, (d) => PERSIAN_DIGITS[d]);
  }

  function toLatinDigits(str) {
    return String(str)
      .replace(/[۰-۹]/g, (d) => String(PERSIAN_DIGITS.indexOf(d)))
      .replace(/[٠-٩]/g, (d) => String(d.charCodeAt(0) - 1632));
  }

  // Conversion core adapted from jalaali-js (MIT).
  const breaks = [
    -61, 9, 38, 199, 426, 686, 756, 818, 1111, 1181, 1210, 1635, 2060, 2097, 2192,
    2262, 2324, 2394, 2456, 3178,
  ];

  function div(a, b) {
    return ~~(a / b);
  }

  function mod(a, b) {
    return a - ~~(a / b) * b;
  }

  function g2d(gy, gm, gd) {
    let d =
      div((gy + div(gm - 8, 6) + 100100) * 1461, 4) +
      div(153 * mod(gm + 9, 12) + 2, 5) +
      gd -
      34840408;
    d = d - div(div(gy + 100100 + div(gm - 8, 6), 100) * 3, 4) + 752;
    return d;
  }

  function d2g(jdn) {
    let j = 4 * jdn + 139361631;
    j = j + div(div(4 * jdn + 183187720, 146097) * 3, 4) * 4 - 3908;
    const i = div(mod(j, 1461), 4) * 5 + 308;
    const gd = div(mod(i, 153), 5) + 1;
    const gm = mod(div(i, 153), 12) + 1;
    const gy = div(j, 1461) - 100100 + div(8 - gm, 6);
    return { gy, gm, gd };
  }

  function jalCal(jy, withoutLeap) {
    const bl = breaks.length;
    const gy = jy + 621;
    let leapJ = -14;
    let jp = breaks[0];
    let jump = 0;
    let jm;
    let i;
    if (jy < jp || jy >= breaks[bl - 1]) {
      throw new Error("Invalid Jalaali year " + jy);
    }
    for (i = 1; i < bl; i += 1) {
      jm = breaks[i];
      jump = jm - jp;
      if (jy < jm) break;
      leapJ = leapJ + div(jump, 33) * 8 + div(mod(jump, 33), 4);
      jp = jm;
    }
    let n = jy - jp;
    leapJ = leapJ + div(n, 33) * 8 + div(mod(n, 33) + 3, 4);
    if (mod(jump, 33) === 4 && jump - n === 4) leapJ += 1;
    const leapG = div(gy, 4) - div((div(gy, 100) + 1) * 3, 4) - 150;
    const march = 20 + leapJ - leapG;
    if (withoutLeap) return { gy, march };
    if (jump - n < 6) n = n - jump + div(jump + 4, 33) * 33;
    let leap = mod(mod(n + 1, 33) - 1, 4);
    if (leap === -1) leap = 4;
    return { leap, gy, march };
  }

  function j2d(jy, jm, jd) {
    const r = jalCal(jy, true);
    return g2d(r.gy, 3, r.march) + (jm - 1) * 31 - div(jm, 7) * (jm - 7) + jd - 1;
  }

  function d2j(jdn) {
    const gy = d2g(jdn).gy;
    let jy = gy - 621;
    const r = jalCal(jy, false);
    const jdn1f = g2d(r.gy, 3, r.march);
    let k = jdn - jdn1f;
    let jm;
    let jd;
    if (k >= 0) {
      if (k <= 185) {
        jm = 1 + div(k, 31);
        jd = mod(k, 31) + 1;
        return { jy, jm, jd };
      }
      k -= 186;
    } else {
      jy -= 1;
      k += 179;
      if (r.leap === 1) k += 1;
    }
    jm = 7 + div(k, 30);
    jd = mod(k, 30) + 1;
    return { jy, jm, jd };
  }

  function toJalaali(gy, gm, gd) {
    return d2j(g2d(gy, gm, gd));
  }

  function toGregorian(jy, jm, jd) {
    return d2g(j2d(jy, jm, jd));
  }

  function monthLength(jy, jm) {
    if (jm <= 6) return 31;
    if (jm <= 11) return 30;
    return jalCal(jy, false).leap === 0 ? 30 : 29;
  }

  function pad(n) {
    return n < 10 ? `0${n}` : String(n);
  }

  /** Gregorian ISO YYYY-MM-DD → Jalali display YYYY/MM/DD (Persian digits). */
  function formatJalali(iso) {
    if (!iso) return "—";
    const m = String(iso).slice(0, 10).match(/^(\d{4})-(\d{2})-(\d{2})$/);
    if (!m) return toPersianDigits(iso);
    const j = toJalaali(+m[1], +m[2], +m[3]);
    return toPersianDigits(`${j.jy}/${pad(j.jm)}/${pad(j.jd)}`);
  }

  /** Parse Jalali input (Persian/Latin digits, / or -) → Gregorian ISO or null. */
  function jalaliInputToISO(raw) {
    if (!raw || !String(raw).trim()) return null;
    const s = toLatinDigits(String(raw).trim()).replace(/[-.]/g, "/");
    const m = s.match(/^(\d{3,4})\/(\d{1,2})\/(\d{1,2})$/);
    if (!m) return null;
    const jy = +m[1];
    const jm = +m[2];
    const jd = +m[3];
    if (jm < 1 || jm > 12 || jd < 1 || jd > monthLength(jy, jm)) return null;
    const g = toGregorian(jy, jm, jd);
    return `${g.gy}-${pad(g.gm)}-${pad(g.gd)}`;
  }

  /** Set a Shamsi text input from Gregorian ISO. */
  function setInputFromISO(input, iso) {
    if (!input) return;
    if (!iso) {
      input.value = "";
      return;
    }
    const m = String(iso).slice(0, 10).match(/^(\d{4})-(\d{2})-(\d{2})$/);
    if (!m) {
      input.value = "";
      return;
    }
    const j = toJalaali(+m[1], +m[2], +m[3]);
    input.value = toPersianDigits(`${j.jy}/${pad(j.jm)}/${pad(j.jd)}`);
  }

  /** Read Shamsi input → ISO, or throw Error with FA message. */
  function readInputISO(input, label) {
    const iso = jalaliInputToISO(input?.value);
    if (!iso) {
      throw new Error(`تاریخ ${label || ""} نامعتبر است`.replace("  ", " ").trim());
    }
    return iso;
  }

  let openPicker = null;

  function closePicker() {
    if (openPicker) {
      openPicker.remove();
      openPicker = null;
    }
  }

  function attachJalaliPicker(input) {
    if (!input || input.dataset.jalaliBound === "1") return;
    input.dataset.jalaliBound = "1";
    input.setAttribute("inputmode", "numeric");
    input.setAttribute("autocomplete", "off");
    input.setAttribute("placeholder", input.getAttribute("placeholder") || "۱۴۰۴/۰۱/۰۱");
    input.classList.add("jalali-input");

    const wrap = document.createElement("div");
    wrap.className = "jalali-wrap";
    input.parentNode.insertBefore(wrap, input);
    wrap.appendChild(input);

    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "jalali-trigger";
    btn.setAttribute("aria-label", "انتخاب تاریخ شمسی");
    btn.innerHTML = `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden="true"><rect x="3" y="5" width="18" height="16" rx="2" stroke="currentColor" stroke-width="1.8"/><path d="M3 10h18M8 3v4M16 3v4" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/></svg>`;
    wrap.appendChild(btn);

    btn.addEventListener("click", (e) => {
      e.preventDefault();
      e.stopPropagation();
      togglePicker(input, wrap);
    });

    input.addEventListener("focus", () => {
      // keep text editable; picker via button
    });
  }

  function togglePicker(input, wrap) {
    if (openPicker && openPicker.dataset.for === input.id) {
      closePicker();
      return;
    }
    closePicker();
    const pop = buildPicker(input);
    pop.dataset.for = input.id || "";
    wrap.appendChild(pop);
    openPicker = pop;
  }

  function buildPicker(input) {
    const pop = document.createElement("div");
    pop.className = "jalali-picker";
    pop.addEventListener("click", (e) => e.stopPropagation());

    let jy, jm, jd;
    const parsed = jalaliInputToISO(input.value);
    if (parsed) {
      const m = parsed.match(/^(\d{4})-(\d{2})-(\d{2})$/);
      const j = toJalaali(+m[1], +m[2], +m[3]);
      jy = j.jy;
      jm = j.jm;
      jd = j.jd;
    } else {
      const now = new Date();
      const j = toJalaali(now.getFullYear(), now.getMonth() + 1, now.getDate());
      jy = j.jy;
      jm = j.jm;
      jd = j.jd;
    }

    const head = document.createElement("div");
    head.className = "jalali-picker-head";
    const prev = document.createElement("button");
    prev.type = "button";
    prev.className = "jalali-nav";
    prev.textContent = "›";
    const next = document.createElement("button");
    next.type = "button";
    next.className = "jalali-nav";
    next.textContent = "‹";
    const title = document.createElement("div");
    title.className = "jalali-picker-title";
    head.append(prev, title, next);
    pop.appendChild(head);

    const week = document.createElement("div");
    week.className = "jalali-weekdays";
    WEEKDAYS.forEach((w) => {
      const s = document.createElement("span");
      s.textContent = w;
      week.appendChild(s);
    });
    pop.appendChild(week);

    const grid = document.createElement("div");
    grid.className = "jalali-days";
    pop.appendChild(grid);

    function render() {
      title.textContent = toPersianDigits(`${MONTHS[jm - 1]} ${jy}`);
      grid.innerHTML = "";
      const firstG = toGregorian(jy, jm, 1);
      const first = new Date(Date.UTC(firstG.gy, firstG.gm - 1, firstG.gd));
      // Saturday=0 in Persian week: JS getUTCDay Sunday=0 → map
      const dow = (first.getUTCDay() + 1) % 7;
      const dim = monthLength(jy, jm);
      for (let i = 0; i < dow; i += 1) {
        const empty = document.createElement("span");
        empty.className = "jalali-day empty";
        grid.appendChild(empty);
      }
      for (let d = 1; d <= dim; d += 1) {
        const cell = document.createElement("button");
        cell.type = "button";
        cell.className = "jalali-day";
        if (d === jd) cell.classList.add("selected");
        cell.textContent = toPersianDigits(d);
        cell.addEventListener("click", () => {
          input.value = toPersianDigits(`${jy}/${pad(jm)}/${pad(d)}`);
          input.dispatchEvent(new Event("change", { bubbles: true }));
          closePicker();
        });
        grid.appendChild(cell);
      }
    }

    prev.addEventListener("click", () => {
      jm -= 1;
      if (jm < 1) {
        jm = 12;
        jy -= 1;
      }
      render();
    });
    next.addEventListener("click", () => {
      jm += 1;
      if (jm > 12) {
        jm = 1;
        jy += 1;
      }
      render();
    });

    render();
    return pop;
  }

  if (typeof document !== "undefined") {
    document.addEventListener("click", () => closePicker());
    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape") closePicker();
    });
  }

  function bindAll(root) {
    (root || document).querySelectorAll("input[data-jalali]").forEach(attachJalaliPicker);
  }

  global.Jalali = {
    formatJalali,
    jalaliInputToISO,
    setInputFromISO,
    readInputISO,
    attachJalaliPicker,
    bindAll,
    toJalaali,
    toGregorian,
    toPersianDigits,
    toLatinDigits,
    MONTHS,
  };
})(window);
