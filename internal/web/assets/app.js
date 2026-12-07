"use strict";
(() => {
  const lang = document.documentElement.lang;
  const t = (de, en) => lang === "en" ? en : de;
  const $ = (id) => document.getElementById(id);
  const node = (tag, text, cls) => {
    const element = document.createElement(tag);
    if (text !== undefined) element.textContent = text;
    if (cls) element.className = cls;
    return element;
  };
  const error = (err) => {
    const parts = String(err.message || err).split(" / ");
    $("error").textContent = lang === "en" && parts.length > 1 ? parts.slice(1).join(" / ") : parts[0];
    $("error").hidden = false;
  };
  const clearError = () => { $("error").hidden = true; };
  const run = (fn) => async (event) => {
    if (event) event.preventDefault();
    clearError();
    try { await fn(event); } catch (err) { error(err); }
  };
  const request = async (path, options = {}) => {
    const headers = { ...options.headers };
    if (options.body && !(options.body instanceof FormData)) headers["Content-Type"] = "application/json";
    const response = await fetch(path, { ...options, headers, credentials: "same-origin", cache: "no-store" });
    const data = await response.json();
    if (!response.ok) {
      const err = new Error(data.error || t("Anfrage fehlgeschlagen", "Request failed"));
      err.status = response.status;
      throw err;
    }
    return data;
  };
  const button = (text, fn, cls = "secondary") => {
    const b = node("button", text, cls);
    b.type = "button";
    b.addEventListener("click", run(fn));
    return b;
  };
  const link = (text, href, cls) => {
    const a = node("a", text, cls);
    a.href = href;
    return a;
  };
  const quizCard = (q, action, href, withPIN = false) => {
    const card = node("article", undefined, "card quiz-card");
    card.dataset.quiz = q.id;
    const details = node("div", undefined, "quiz-card-details");
    details.append(node("h2", q.title));
    details.append(node("p", Number.isInteger(q.image_count)
      ? `${q.image_count} ${t("Bilder", "pictures")} · ${q.player_count} / ${q.max_players} ${t("Teilnehmer", "players")}`
      : (q.open ? t("Geöffnet", "Open") : t("Geschlossen", "Closed")), "muted"));
    const qr = node("img", undefined, "quiz-card-qr");
    qr.src = `/public/quizzes/${q.id}/qr${withPIN ? "?include_pin=1" : ""}`;
    qr.alt = `${t("QR-Code zum Beitreten", "QR code to join")}: ${q.title}`;
    qr.width = qr.height = 128;
    qr.loading = "lazy";
    const trigger = node("button", undefined, "qr-trigger");
    trigger.type = "button";
    trigger.dataset.qr = "";
    trigger.setAttribute("aria-label", t("QR-Code vergrößern", "Enlarge QR code"));
    trigger.append(qr);
    card.append(details, trigger, link(action, href, "button quiz-action"));
    return card;
  };
  let qrBlob, qrObjectURL, qrGeneration = 0;
  document.addEventListener("click", async (event) => {
    const trigger = event.target.closest("[data-qr]");
    if (!trigger) return;
    try { await window.QuizUI.beforeShare?.(); }
    catch (err) { error(err); return; }
    const img = trigger.querySelector("img");
    const generation = ++qrGeneration;
    const large = $("qr-large");
    large.width = large.height = Math.max(320, Math.ceil(img.getBoundingClientRect().width * 2));
    large.src = img.src;
    $("qr-status").className = "muted";
    $("qr-status").textContent = t("QR-Code wird geladen …", "Loading QR code …");
    $("copy-qr").disabled = true;
    $("download-qr").removeAttribute("href");
    $("qr-dialog").showModal();
    qrBlob = fetch(img.src, { credentials: "same-origin", cache: "no-store" }).then(async (response) => {
      if (!response.ok) throw new Error(t("QR-Code konnte nicht geladen werden", "Could not load QR code"));
      return response.blob();
    });
    qrBlob.then((blob) => {
      if (generation !== qrGeneration) return;
      if (qrObjectURL) URL.revokeObjectURL(qrObjectURL);
      qrObjectURL = URL.createObjectURL(blob);
      $("download-qr").href = qrObjectURL;
      $("copy-qr").disabled = false;
      $("qr-status").textContent = t("Als Bild kopieren und direkt im Chat einfügen.", "Copy the image and paste it into your chat.");
    }, (err) => {
      if (generation !== qrGeneration) return;
      $("qr-status").className = "error";
      $("qr-status").textContent = err.message;
    });
  });
  $("close-qr").addEventListener("click", () => $("qr-dialog").close());
  $("qr-dialog").addEventListener("close", () => {
    qrGeneration++;
    if (qrObjectURL) { URL.revokeObjectURL(qrObjectURL); qrObjectURL = undefined; }
  });
  $("copy-qr").addEventListener("click", async () => {
    try {
      if (!window.ClipboardItem || !navigator.clipboard?.write) {
        throw new Error(t("Dieser Browser unterstützt kein Kopieren von Bildern. Bitte „Bild speichern“ verwenden.", "This browser cannot copy images. Please use Save image."));
      }
      await navigator.clipboard.write([new ClipboardItem({ "image/png": qrBlob })]);
      $("qr-status").className = "success";
      $("qr-status").textContent = t("QR-Code kopiert – jetzt im Chat einfügen.", "QR code copied – paste it into your chat.");
    } catch (err) {
      $("qr-status").className = "error";
      $("qr-status").textContent = `${t("Kopieren nicht möglich. „Bild speichern“ bleibt verfügbar.", "Copy failed. Save image remains available.")} ${err.message}`;
    }
  });
  window.QuizUI = { t, $, node, error, clearError, run, request, button, link, quizCard };
  document.querySelectorAll("[data-language]").forEach((b) => {
    b.addEventListener("click", () => {
      document.cookie = `quiz_language=${b.dataset.language}; Path=/; Max-Age=31536000; SameSite=Lax${location.protocol === "https:" ? "; Secure" : ""}`;
      location.reload();
    });
  });
  const mode = document.body.dataset.mode;
  const qid = document.body.dataset.quiz;
  if (mode === "home") {
    let refreshing = false, previous;
    const refresh = async () => {
      if (refreshing) return;
      refreshing = true;
      try {
        const quizzes = await request("/public/quizzes");
        clearError();
        const snapshot = JSON.stringify(quizzes);
        if (snapshot === previous || $("qr-dialog").open) return;
        const focused = document.activeElement;
        const focusedQuiz = focused?.closest(".quiz-card")?.dataset.quiz;
        const focusClass = focused?.classList.contains("qr-trigger") ? "qr-trigger" : "quiz-action";
        const cards = quizzes.map((q) => quizCard(q, t("Mitspielen →", "Join →"), q.join_url || `/play/${q.id}`, q.can_share_pin));
        $("quiz-list").replaceChildren(...(cards.length ? cards : [node("p", t("Noch kein Quiz geöffnet. Der Admin gibt es hier frei.", "No quiz is open yet. Your host will open one here."), "muted")]));
        previous = snapshot;
        cards.find((card) => card.dataset.quiz === focusedQuiz)?.querySelector("." + focusClass)?.focus({ preventScroll: true });
      } catch (err) {
        error(err);
      } finally {
        refreshing = false;
      }
    };
    refresh();
    setInterval(() => { if (!document.hidden) refresh(); }, 5000);
    document.addEventListener("visibilitychange", () => { if (!document.hidden) refresh(); });
    window.addEventListener("pageshow", (event) => { if (event.persisted) refresh(); });
    $("qr-dialog").addEventListener("close", refresh);
    return;
  }
  if (!["play", "moderate"].includes(mode)) return;
  const moderator = mode === "moderate";
  const publicBase = `/public/quizzes/${qid}`;
  const base = moderator ? `/moderate/${qid}` : publicBase;
  let state, source, csrf, overviewInfo, offset = 0, pending = false, pendingChoice;
  let useOriginal = false, detailsPlayer, detailsGeneration = 0;
  let entered = true;
  let lastSync = Date.now();
  const choices = new Map();
  const formatTime = (ms) => ms == null ? "—" : `${(ms / 1000).toLocaleString(lang, { minimumFractionDigits: 2, maximumFractionDigits: 3 })} s`;
  let invitation = "";
  const setInvitation = (token) => {
    invitation = token;
    $("quiz-pin").disabled = !!token;
    $("quiz-pin").required = !token;
    $("quiz-pin").value = "";
    $("quiz-pin").placeholder = token ? "••••" : "";
    $("invitation-note").hidden = !token;
  };
  const readInvitation = (fragment) => {
    if (fragment.has("invite")) setInvitation(fragment.get("invite") || "");
    else if (fragment.has("pin")) {
      setInvitation("");
      $("quiz-pin").value = fragment.get("pin");
    }
  };
  if (!moderator) {
    const readURLInvitation = () => {
      const fragment = new URLSearchParams(location.hash.slice(1));
      if (fragment.has("pin") || fragment.has("invite")) {
        readInvitation(fragment);
        clearError();
        fragment.delete("pin");
        fragment.delete("invite");
        const clean = new URL(location.href);
        clean.hash = fragment.toString();
        history.replaceState(history.state, "", clean);
      }
    };
    readURLInvitation();
    window.addEventListener("hashchange", readURLInvitation);
  }
  const connection = (message, status = "pending") => {
    $("connection").textContent = message;
    $("connection").className = `sync-badge sync-${status}`;
  };
  const synced = () => {
    lastSync = Date.now();
    connection(t("Live verbunden", "Live connected"), "connected");
  };
  const clock = () => {
    if (source && source.readyState === EventSource.OPEN && Date.now() - lastSync > 35000) {
      connection(t("Synchronisation verzögert", "Synchronization delayed"), "error");
    }
    if (!state || state.phase !== "question") { $("countdown").textContent = "—"; return; }
    const left = Math.max(0, Math.ceil((state.started_at + state.bonus_seconds * 1000 - (Date.now() + offset)) / 1000));
    $("countdown").textContent = `${Math.floor(left / 60)}:${String(left % 60).padStart(2, "0")}`;
    $("timer").classList.toggle("timer-expired", left === 0);
    $("timer-caption").textContent = left > 0 ? t("Zeitbonus", "Speed bonus") : t("Tippen weiter möglich", "You can still guess");
  };
  const filter = () => {
    const text = $("person-filter").value.toLocaleLowerCase(lang);
    choices.forEach((b) => { b.hidden = !b.dataset.name.toLocaleLowerCase(lang).includes(text); });
  };
  const updateOverview = (info) => {
    const previousLink = overviewInfo?.join_url;
    overviewInfo = info;
    $("game-panel").hidden = false;
    $("game-title").textContent = info.title;
    $("overview-images").textContent = info.image_count;
    $("overview-persons").textContent = info.person_count;
    $("overview-players").textContent = `${info.player_count} / ${info.max_players}`;
    if (info.join_url) {
      document.querySelectorAll("[data-join-link]").forEach((a) => { a.href = info.join_url; });
      if (!moderator && !info.joined) {
        readInvitation(new URLSearchParams(new URL(info.join_url).hash.slice(1)));
      }
    }
    const qrURL = publicBase + "/qr" + (info.can_share_pin ? "?include_pin=1" : "");
    if (info.can_share_pin && previousLink && previousLink !== info.join_url) {
      $("overview-qr").src = qrURL + "&v=" + Date.now();
    } else if ($("overview-qr").getAttribute("src")?.split("&v=")[0] !== qrURL) $("overview-qr").src = qrURL;
    $("bonus-rules").textContent = t(`Richtig geraten: 1000 Punkte plus bis zu 500 Zeitbonus. Der Bonus sinkt innerhalb von ${info.bonus_seconds} Sekunden auf 0.`,
      `Correct guess: 1000 points plus up to 500 speed bonus. The bonus decreases to 0 over ${info.bonus_seconds} seconds.`);
    const available = info.open && info.phase !== "finished" && info.player_count < info.max_players;
    const phaseText = {
      lobby: state?.waiting_for_release
        ? t("Eine Bildrunde läuft bereits. Du wartest auf die nächste Freigabe.", "A picture round is running. You are waiting for the next release.")
        : "",
      question: t("Das Quiz läuft bereits. Nach dem Beitritt wartest du auf die nächste Bildfreigabe.", "The quiz is running. After joining, wait for the next picture release."),
      revealed: t("Die aktuelle Runde ist aufgelöst.", "The current round has been revealed."),
      skipped: t("Die nächste Runde startet bald.", "The next round will start soon."),
      finished: t("Dieses Quiz ist beendet.", "This quiz has finished.")
    };
    $("overview-phase").textContent = !info.joined && !moderator && !available && info.phase !== "finished"
      ? t("Derzeit ist kein Beitritt möglich: Das Quiz ist geschlossen oder voll.", "Joining is currently unavailable: the quiz is closed or full.")
      : phaseText[info.phase];
    $("overview-phase").hidden = !$("overview-phase").textContent;
    if (!moderator) {
      $("join-panel").hidden = info.joined || !available;
      $("entry-actions").hidden = !info.joined;
      $("enter-quiz").hidden = entered;
      $("joined-as").textContent = info.joined ? `${t("Du spielst als", "You are playing as")} ${info.player_name}` : "";
    }
    $("lobby-status").hidden = info.phase !== "lobby" || (!moderator && (!info.joined || !entered));
    $("lobby-status").textContent = state?.waiting_for_release
      ? t("Du bist in der Lobby. Warte auf die nächste Bildfreigabe durch den Moderator.", "You are in the lobby. Wait for the moderator to release the next picture.")
      : t("Alle warten in der Lobby auf den Start durch den Moderator.", "Everyone is waiting in the lobby for the moderator to start.");
    $("round-label").textContent = t("Quiz-Übersicht", "Quiz overview");
  };
  const rememberEntry = (value) => {
    entered = value;
    history.replaceState({ ...history.state, quizEntered: value ? qid : null }, "");
  };
  const showJoin = () => {
    source?.close();
    state = undefined;
    rememberEntry(false);
    $("quiz-overview").hidden = false;
    ["round-panel", "score-panel", "phase-message", "guess-count", "timer", "timer-caption", "show-overview"].forEach((id) => { $(id).hidden = true; });
    $("game-image").removeAttribute("src");
    updateOverview({ ...overviewInfo, joined: false, player_name: "", can_share_pin: moderator, join_url: undefined });
    if (!moderator) document.querySelectorAll("[data-join-link]").forEach((a) => { a.href = `/play/${qid}`; });
  };
  const renderPicture = () => {
    const visible = entered && ["question", "revealed"].includes(state?.phase);
    const url = visible ? (useOriginal && state.original_url ? state.original_url : state.image_url) : "";
    if (url) {
      if ($("game-image").getAttribute("src") !== url) $("game-image").src = url;
    } else $("game-image").removeAttribute("src");
    const toggle = $("toggle-original");
    if (toggle) {
      toggle.disabled = state?.phase !== "revealed" || !state.original_url;
      toggle.textContent = useOriginal ? t("Bild mit Stickern anzeigen", "Show picture with stickers") : t("Original anzeigen", "Show original");
      toggle.setAttribute("aria-pressed", String(useOriginal));
    }
  };
  const showResultDetails = async (row) => {
    const generation = ++detailsGeneration;
    detailsPlayer = row.participant_id;
    $("result-details").hidden = false;
    $("result-player-title").textContent = `${t("Punkteverteilung", "Score breakdown")}: ${row.name}`;
    $("round-results").replaceChildren(node("p", t("Lädt …", "Loading …")));
    let rounds;
    try { rounds = await request(`${base}/results/${row.participant_id}`); }
    catch (err) {
      if (generation === detailsGeneration) $("round-results").replaceChildren(node("p", err.message, "error"));
      throw err;
    }
    if (generation !== detailsGeneration || state.phase !== "finished" || !state.standings.some((r) => r.participant_id === row.participant_id)) return;
    const table = node("table");
    const head = node("thead"), heading = node("tr"), body = node("tbody");
    [t("Bild", "Picture"), t("Tipp", "Guess"), t("Lösung", "Solution"), t("Ergebnis", "Result"), t("Tippzeit", "Guess time"), t("Basis", "Base"), t("Bonus", "Bonus"), t("Punkte", "Points")].forEach((label) => heading.append(node("th", label)));
    head.append(heading);
    rounds.forEach((result) => {
      const tr = node("tr");
      const outcome = result.status === "skipped" ? t("Übersprungen", "Skipped")
        : !result.answered ? t("Kein Tipp", "No guess") : result.correct ? t("Richtig", "Correct") : t("Falsch", "Incorrect");
      [result.round, result.answer_name || "—", result.solution_name || "—", outcome, formatTime(result.elapsed_ms), result.base_points, result.bonus_points, result.points]
        .forEach((value) => tr.append(node("td", String(value))));
      body.append(tr);
    });
    table.append(head, body);
    $("round-results").replaceChildren(table);
  };
  const renderScores = () => {
    const finale = state.finale;
    $("finale-controls").hidden = !finale;
    $("podium").hidden = !finale;
    $("remaining-players").hidden = !finale;
    if (finale) {
      $("finale-status").textContent = finale.total === 0 ? t("Keine Teilnehmer im Quiz.", "No participants in this quiz.")
        : finale.complete ? t("Alle Plätze sind aufgedeckt – Glückwunsch!", "All places revealed – congratulations!")
          : t(`${finale.revealed} / ${finale.total} Teilnehmer aufgedeckt. Der Moderator deckt vom letzten bis zum ersten Platz auf.`,
            `${finale.revealed} / ${finale.total} participants revealed. The moderator reveals places from last to first.`);
      const ranks = finale.total >= 3 ? [2, 1, 3] : finale.total === 2 ? [2, 1] : finale.total === 1 ? [1] : [];
      $("podium").replaceChildren(...ranks.map((rank) => {
        const step = node("article", undefined, `podium-step podium-rank-${rank}`);
        const people = node("div", undefined, "podium-people");
        const rows = state.standings.filter((r) => r.rank === rank);
        if (rows.length) {
          rows.forEach((r) => {
            const person = node("div", undefined, "podium-person");
            person.append(node("strong", r.name), node("p", `${r.points} ${t("Punkte", "points")} · ${r.hits} ${t("Treffer", "hits")}`));
            people.append(person);
          });
        } else {
          people.append(node("strong", finale.complete ? "—" : "?"),
            node("p", finale.complete ? t("Rang entfällt bei Gleichstand", "Place omitted due to a tie") : t("Noch verdeckt", "Not revealed yet"), "muted"));
        }
        step.append(people, node("div", `#${rank}`, "podium-platform"));
        return step;
      }));
      $("remaining-players").replaceChildren(...state.standings.filter((r) => r.rank > 3).map((r) => {
        const line = node("article", undefined, "ranking-row");
        line.append(node("strong", `#${r.rank} · ${r.name}`), node("span", `${r.points} ${t("Punkte", "points")}`));
        return line;
      }));
    } else {
      $("podium").replaceChildren();
      $("remaining-players").replaceChildren();
    }
    $("standings").replaceChildren(...state.standings.map((row) => {
      const tr = node("tr", undefined, row.participant_id === state.own_id ? "own" : "");
      [row.rank, row.name, row.hits, row.hits ? formatTime(row.time_ms) : "—",
        row.attempts ? formatTime(row.total_time_ms) : "—", row.base_points, row.bonus_points, row.points]
        .forEach((value) => tr.append(node("td", String(value))));
      const detail = node("td");
      if (finale) detail.append(button(t("Bilddetails", "Round details"), () => showResultDetails(row)));
      else detail.textContent = "—";
      tr.append(detail);
      return tr;
    }));
    if (!finale || !state.standings.some((row) => row.participant_id === detailsPlayer)) {
      detailsPlayer = undefined;
      detailsGeneration++;
      $("result-details").hidden = true;
      $("round-results").replaceChildren();
    }
  };
  const draw = (next) => {
    if (state?.round_id !== next.round_id && next.phase === "question") rememberEntry(true);
    if (state?.round_id !== next.round_id || next.phase !== "revealed") useOriginal = false;
    if (state?.round_id !== next.round_id) $("person-filter").value = "";
    state = next;
    offset = state.server_time - Date.now();
    updateOverview({ ...overviewInfo, title: state.title, phase: state.phase,
      image_count: state.round_count, person_count: state.options.length,
      player_count: state.total, joined: !!state.own_id, player_name: state.own_name, bonus_seconds: state.bonus_seconds,
      join_url: state.join_url || overviewInfo.join_url, can_share_pin: !!state.join_url || overviewInfo.can_share_pin });
    const onOverview = !entered || state.phase === "lobby";
    $("quiz-overview").hidden = !onOverview;
    $("show-overview").hidden = onOverview || moderator;
    if (!onOverview) $("round-label").textContent = `${t("Runde", "Round")} ${state.round_no} / ${state.round_count}`;
    $("players").replaceChildren(...state.players.map((name) => node("li", name)));
    const roundVisible = !onOverview && ["question", "revealed"].includes(state.phase);
    $("round-panel").hidden = !roundVisible;
    renderPicture();
    $("companion").textContent = state.text || "";
    $("companion").hidden = !state.text;
    $("guess-count").hidden = !roundVisible;
    $("guess-count").textContent = `${state.guessed} / ${state.total} ${t("haben getippt", "have guessed")}`;
    $("timer").hidden = $("timer-caption").hidden = !roundVisible || state.phase !== "question";
    const selected = state.options.find((option) => option.key === (pendingChoice || state.own_choice));
    $("answer-status").textContent = moderator ? t("Namensauswahl der Teilnehmer · du moderierst ohne eigenen Tipp", "Participant choices · you are moderating without guessing")
      : selected ? `${t("Dein Tipp", "Your guess")}: ${selected.name} · ${pending ? t("wird gespeichert …", "saving …") : t("gespeichert ✓", "saved ✓")}`
        : t("Noch kein Name ausgewählt", "No name selected yet");
    $("answer-status").classList.toggle("has-selection", !!selected && !moderator);
    $("reveal-panel").hidden = !state.reveal || state.phase !== "revealed";
    $("solution").textContent = state.reveal ? `${t("Das ist", "This is")} ${state.reveal.name}` : "";
    const result = state.reveal;
    $("result-icon").hidden = !result || moderator;
    $("result-icon").textContent = result?.correct ? "🍾" : "😢";
    $("reveal-panel").classList.toggle("result-correct", !!result?.correct && !moderator);
    $("reveal-panel").classList.toggle("result-incorrect", !!result && !result.correct && !moderator);
    $("correctness").textContent = !result || moderator ? "" : result.correct
      ? t(`Richtig geraten! Dein Tipp war ${result.answer_name}.`, `Correct! Your guess was ${result.answer_name}.`)
      : result.answered ? t(`Leider falsch: Du hast ${result.answer_name} getippt. Richtig ist ${result.name}.`,
        `Incorrect: you guessed ${result.answer_name}. The answer is ${result.name}.`)
        : t("Du hast keinen Tipp abgegeben.", "You did not submit a guess.");
    $("guess-detail").textContent = result && !moderator && result.answered
      ? `${t("Dein letzter Tipp nach", "Your last guess after")} ${formatTime(result.elapsed_ms)}` : "";
    $("round-award").textContent = result && !moderator
      ? `${result.base_points} ${t("Basispunkte", "base points")} + ${result.bonus_points} ${t("Zeitbonus", "speed bonus")} = ${result.points} ${t("Punkte", "points")}` : "";
    $("answer-panel").hidden = state.phase !== "question";
    $("answer-timing-hint").textContent = t(`Tipps bis zur Auflösung änderbar. Nach ${state.bonus_seconds} Sekunden weiterhin möglich, aber ohne Zeitbonus.`,
      `Change your guess until reveal. Guesses remain possible after ${state.bonus_seconds} seconds, without a speed bonus.`);
    const validKeys = new Set(state.options.map((option) => option.key));
    choices.forEach((b, key) => { if (!validKeys.has(key)) { b.remove(); choices.delete(key); } });
    for (const option of state.options) {
        let b = choices.get(option.key);
        if (!b) {
          b = button("", async () => {
            if (moderator || pending || state.phase !== "question") return;
            const roundID = state.round_id;
            pending = true;
            pendingChoice = option.key;
            draw(state);
            try {
              await request(publicBase + "/answers", { method: "POST", body: JSON.stringify({ round_id: roundID, choice: option.key }) });
              draw(await request(base + "/state"));
            } catch (err) {
              if (err.status === 401) showJoin();
              throw err;
            } finally { pending = false; pendingChoice = undefined; if (state) draw(state); }
          }, "choice");
          b.dataset.name = option.name;
          b.append(node("span", "✓", "choice-check"), node("span", option.name));
          choices.set(option.key, b);
          $("choices").append(b);
        }
        const pressed = !moderator && (pendingChoice || state.own_choice) === option.key;
        b.setAttribute("aria-pressed", String(pressed));
        b.setAttribute("aria-label", option.name);
        b.disabled = moderator || pending || state.phase !== "question";
        b.querySelector(".choice-check").hidden = !pressed;
    }
    filter();
    $("phase-message").hidden = onOverview || (!state.finale_pending && !["skipped", "finished"].includes(state.phase));
    $("phase-message").textContent = state.finale_pending ? t("Alle Bilder sind durch – gleich beginnt die Siegerehrung!", "All pictures are done – the awards are about to begin!")
      : state.phase === "skipped" ? t("Runde übersprungen. Warte auf die nächste Runde.", "Round skipped. Waiting for the next round.")
        : t("Quiz beendet – danke fürs Mitspielen!", "Quiz finished – thanks for playing!");
    $("score-panel").hidden = onOverview || state.finale_pending || !["revealed", "skipped", "finished"].includes(state.phase);
    $("score-title").textContent = state.phase === "finished" ? t("Siegerehrung · Treffer vor Tempo", "Awards · accuracy before speed")
      : moderator ? t("Zwischenstand · Top 10", "Standings · top 10") : t("Zwischenstand · Top 10 + dein Platz", "Standings · top 10 + your place");
    renderScores();
    document.querySelectorAll("[data-control]").forEach((b) => {
      const action = b.dataset.control;
      b.disabled = action === "start" ? state.phase !== "lobby"
        : action === "reveal-result" ? state.phase !== "finished" || !state.finale || state.finale.complete
        : ["restart", "reset"].includes(action) ? state.round_no === 0
        : ["reveal", "skip"].includes(action) ? state.phase !== "question"
          : action === "next" ? !["revealed", "skipped"].includes(state.phase)
            : state.phase === "finished";
      if (action === "next") b.textContent = state.finale_pending ? t("Zum Finale", "Start awards") : t("Nächste Runde", "Next round");
    });
    clock();
  };
  const connect = () => {
    if (source) source.close();
    source = new EventSource(base + "/events");
    connection(t("Verbinde …", "Connecting …"));
    source.addEventListener("open", synced);
    source.addEventListener("state", (event) => {
      try { draw(JSON.parse(event.data)); synced(); } catch (err) { connection(t("Synchronisationsfehler", "Synchronization error"), "error"); error(err); }
    });
    source.addEventListener("heartbeat", (event) => {
      const serverTime = Number(event.data);
      if (!Number.isFinite(serverTime)) {
        connection(t("Synchronisationsfehler", "Synchronization error"), "error");
        error(new Error(t("Ungültiger Heartbeat", "Invalid heartbeat")));
        return;
      }
      offset = serverTime - Date.now();
      synced();
    });
    source.addEventListener("error", () => connection(t("Sync unterbrochen · verbinde erneut …", "Sync lost · reconnecting …"), "error"));
    source.addEventListener("revoked", () => {
      source.close();
      if (!moderator) showJoin();
      connection(t("Sitzung beendet", "Session ended"), "error");
      error(new Error(t("Sitzung beendet oder Quiz gelöscht. Bitte neu beitreten.", "Session ended or quiz deleted. Please rejoin.")));
    });
  };
  $("join-form")?.addEventListener("submit", run(async () => {
    try {
      await request(publicBase + "/join", { method: "POST", body: JSON.stringify({ name: $("player-name").value.trim(), pin: $("quiz-pin").value, invite: invitation }) });
    } catch (err) {
      if (err.status === 410 && invitation) {
        setInvitation("");
        $("quiz-pin").focus();
      }
      throw err;
    }
    updateOverview(await request(publicBase));
    rememberEntry(true);
    draw(await request(base + "/state"));
    connect();
  }));
  $("enter-quiz")?.addEventListener("click", run(async () => {
    rememberEntry(true);
    draw(await request(base + "/state"));
  }));
  $("show-overview").addEventListener("click", () => { rememberEntry(false); if (state) draw(state); });
  $("person-filter").addEventListener("input", filter);
  $("toggle-original")?.addEventListener("click", run(async () => {
    if (state?.phase !== "revealed" || !state.original_url) throw new Error(t("Original erst nach der Auflösung verfügbar.", "Original available only after reveal."));
    useOriginal = !useOriginal;
    renderPicture();
  }));
  $("game-image").addEventListener("error", () => {
    error(new Error(t("Das Bild konnte nicht geladen werden.", "The picture could not be loaded.")));
    if (useOriginal) { useOriginal = false; renderPicture(); }
  });
  document.querySelectorAll("[data-control]").forEach((b) => b.addEventListener("click", run(async () => {
    if (b.dataset.control === "restart" && !confirm(t("Aktuelle Runde neu starten? Alle Tipps und Punkte dieser Runde werden gelöscht.", "Restart this round? Its guesses and points will be deleted."))) return;
    if (b.dataset.control === "reset" && !confirm(t("Gesamtes Quiz zurücksetzen? Alle Antworten und Punkte werden gelöscht. Teilnehmer bleiben in der Lobby.", "Reset the entire quiz? All answers and points will be deleted. Participants remain in the lobby."))) return;
    if (b.dataset.control === "stop" && !confirm(t("Quiz endgültig beenden?", "Finish the quiz permanently?"))) return;
    b.disabled = true;
    try {
      draw(await request(`${base}/control/${b.dataset.control}`, { method: "POST", headers: { "X-CSRF-Token": csrf } }));
    } finally { if (state) draw(state); }
  })));
  window.addEventListener("pagehide", () => source?.close());
  window.addEventListener("pageshow", (event) => {
    if (event.persisted && (moderator || overviewInfo?.joined)) {
      run(async () => { draw(await request(base + "/state")); connect(); })();
    }
  });
  setInterval(clock, 250);
  setInterval(() => {
    if (!moderator && !state && overviewInfo && !document.hidden) {
      request(publicBase).then(updateOverview, error);
    }
  }, 5000);
  run(async () => {
    if (moderator) {
      const info = await request("/admin/session");
      if (!info.authenticated) { location.assign("/admin"); return; }
      csrf = info.csrf;
    }
    updateOverview(await request(publicBase));
    connection(moderator || overviewInfo.joined ? t("Verbinde …", "Connecting …") : t("Bereit zum Beitreten", "Ready to join"));
    if (moderator || overviewInfo.joined) {
      draw(await request(base + "/state"));
      connect();
    }
  })();
})();
