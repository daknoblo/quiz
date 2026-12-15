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
  const quizCard = (q, action, href) => {
    const card = node("article", undefined, "card quiz-card");
    card.dataset.quiz = q.id;
    const details = node("div", undefined, "quiz-card-details");
    details.append(node("h2", q.title));
    details.append(node("p", `${t("Quiz-ID", "Quiz ID")} ${q.short_id} · ${q.open ? t("Beitritt geöffnet", "Joining open") : t("Beitritt geschlossen", "Joining closed")}`, "muted"));
    const qr = node("img", undefined, "quiz-card-qr");
    qr.src = `/public/quizzes/${q.id}/qr`;
    qr.alt = `${t("QR-Code zum Beitreten", "QR code to join")}: ${q.title}`;
    qr.width = qr.height = 128;
    qr.loading = "lazy";
    const trigger = node("button", undefined, "qr-trigger");
    trigger.type = "button";
    trigger.dataset.qr = q.id;
    trigger.setAttribute("aria-label", t("Teilen-Dialog mit QR-Code öffnen", "Open share dialog with QR code"));
    trigger.append(qr);
    card.append(details, trigger, link(action, href, "button quiz-action"));
    return card;
  };
  const shareURL = (id) => document.body.dataset.mode === "admin" ? `/admin/api/quizzes/${id}/share` : `/public/quizzes/${id}/share`;
  // Plain text always; rich text additionally, so Teams renders the link as clickable.
  const copyText = async (text, html) => {
    if (navigator.clipboard?.write && window.ClipboardItem) {
      try {
        await navigator.clipboard.write([new ClipboardItem({
          "text/plain": new Blob([text], { type: "text/plain" }), "text/html": new Blob([html], { type: "text/html" })
        })]);
        return;
      } catch { /* fall through to plain text */ }
    }
    if (navigator.clipboard?.writeText) {
      try { await navigator.clipboard.writeText(text); return; } catch { /* fall through to selection */ }
    }
    const area = $("share-text");
    area.focus();
    area.select();
    if (!document.execCommand("copy")) throw new Error("copy failed");
  };
  let shareData, shareGeneration = 0, tileState;
  const copiedTimers = new Map();
  const releaseTile = () => {
    if (tileState) URL.revokeObjectURL(tileState.src);
    tileState = undefined;
    $("tile-preview").replaceChildren();
  };
  const resetCopyButtons = () => {
    document.querySelectorAll("#qr-dialog [data-copy]").forEach((b) => {
      clearTimeout(copiedTimers.get(b));
      b.textContent = b.dataset.label;
      b.disabled = true;
    });
  };
  const flashCopied = (b) => {
    clearTimeout(copiedTimers.get(b));
    b.textContent = t("Kopiert ✓", "Copied ✓");
    copiedTimers.set(b, setTimeout(() => { b.textContent = b.dataset.label; }, 3000));
    $("qr-status").className = "success";
    $("qr-status").textContent = t("Kopiert – jetzt im Teams-Chat einfügen (Strg+V).", "Copied – now paste it into your Teams chat (Ctrl+V).");
  };
  const copyFailed = (message) => {
    $("qr-status").className = "error";
    $("qr-status").textContent = message;
  };
  const loadTile = async (id, share) => {
    const response = await fetch(`/public/quizzes/${id}/qr?v=${Date.now()}`, { credentials: "same-origin", cache: "no-store" });
    if (!response.ok) throw new Error("qr");
    const blob = await response.blob();
    const src = URL.createObjectURL(blob);
    try {
      const probe = new Image();
      probe.src = src;
      await probe.decode();
      const dataURI = await new Promise((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => resolve(reader.result);
        reader.onerror = () => reject(reader.error);
        reader.readAsDataURL(blob);
      });
      const qr = { src, size: window.QuizTile.qrSize(probe.naturalWidth) };
      return { src, dataURI, qr, node: window.QuizTile.build(share, qr) };
    } catch (err) {
      URL.revokeObjectURL(src);
      throw err;
    }
  };
  document.addEventListener("click", async (event) => {
    const trigger = event.target.closest("[data-qr]");
    if (!trigger) return;
    const id = trigger.dataset.qr || document.body.dataset.quiz;
    try { await window.QuizUI.beforeShare?.(); }
    catch (err) { error(err); return; }
    const generation = ++shareGeneration;
    shareData = undefined;
    releaseTile();
    resetCopyButtons();
    $("qr-large").src = `/public/quizzes/${id}/qr?v=${Date.now()}`;
    $("share-text").value = "";
    $("qr-status").className = "muted";
    $("qr-status").textContent = t("Wird geladen …", "Loading …");
    $("qr-dialog").showModal();
    try {
      const share = await request(shareURL(id));
      if (generation !== shareGeneration) return;
      shareData = share;
      $("share-text").value = share.text;
      $("copy-share").disabled = false;
      try {
        const loaded = await loadTile(id, share);
        if (generation !== shareGeneration) { URL.revokeObjectURL(loaded.src); return; }
        tileState = loaded;
        $("tile-preview").replaceChildren(loaded.node);
        $("copy-tile").disabled = false;
        $("copy-image").disabled = false;
        $("qr-status").textContent = "";
      } catch {
        if (generation !== shareGeneration) return;
        $("qr-status").className = "error";
        $("qr-status").textContent = t("Kachel nicht verfügbar – der Text lässt sich weiterhin kopieren.", "Tile unavailable – the text can still be copied.");
      }
    } catch (err) {
      if (generation !== shareGeneration) return;
      $("qr-status").className = "error";
      $("qr-status").textContent = err.message;
    }
  });
  $("close-qr").addEventListener("click", () => $("qr-dialog").close());
  $("qr-dialog").addEventListener("close", () => { shareGeneration++; releaseTile(); resetCopyButtons(); });
  document.querySelectorAll("#qr-dialog [data-copy]").forEach((b) => { b.dataset.label = b.textContent; });
  const canCopyImage = Boolean(navigator.clipboard?.write && window.ClipboardItem);
  $("copy-image").hidden = !canCopyImage;
  // Main path: rich tile (HTML with embedded QR) plus the plain text of the former copy button.
  $("copy-tile").addEventListener("click", async () => {
    if (!shareData || !tileState) return;
    try {
      await copyText(shareData.text, window.QuizTile.html(tileState.node, tileState.qr, tileState.dataURI));
      flashCopied($("copy-tile"));
    } catch { textSelected(); }
  });
  $("copy-image").addEventListener("click", async () => {
    if (!shareData || !tileState) return;
    try {
      const picture = window.QuizTile.png(shareData, tileState.qr);
      await navigator.clipboard.write([new ClipboardItem({ "image/png": picture })]);
      flashCopied($("copy-image"));
    } catch {
      copyFailed(t("Das Bild konnte nicht kopiert werden. „Kachel kopieren“ oder „Nur Text kopieren“ verwenden.", "The picture could not be copied. Use “Copy tile” or “Copy text only”."));
    }
  });
  // Fallback: the former text copy (plain text plus a clickable link).
  const textSelected = () => {
    $("share-text").focus();
    $("share-text").select();
    copyFailed(t("Automatisches Kopieren nicht möglich. Der Text ist markiert: mit Strg+C kopieren.", "Automatic copying is not available. The text is selected: copy it with Ctrl+C."));
  };
  $("copy-share").addEventListener("click", async () => {
    if (!shareData) return;
    try {
      await copyText(shareData.text, shareData.html);
      flashCopied($("copy-share"));
    } catch { textSelected(); }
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
    const idPattern = /^[23456789ABCDEFGHJKMNPQRSTVWXYZ]{6}$/;
    const typedID = () => $("quiz-id").value.toUpperCase().replace(/[\s-]/g, "");
    const showStep = (credentials) => {
      $("join-step-id").hidden = credentials;
      $("join-step-credentials").hidden = !credentials;
      (credentials ? $("quiz-pin") : $("quiz-id")).focus();
    };
    const nextStep = () => {
      const raw = typedID();
      if (!idPattern.test(raw)) {
        throw new Error(t("Bitte die sechsstellige Quiz-ID eingeben (Buchstaben und Ziffern 2–9; ohne 0, 1, O, I, L).", "Please enter the six-character quiz ID (letters and digits 2–9; no 0, 1, O, I, L)."));
      }
      $("join-id-display").textContent = `${raw.slice(0, 3)}-${raw.slice(3)}`;
      showStep(true);
    };
    $("join-form").addEventListener("submit", run(async () => {
      if (!$("join-step-id").hidden) { nextStep(); return; }
      const name = $("player-name").value.trim();
      if (!/^[0-9]{4}$/.test($("quiz-pin").value)) throw new Error(t("Die PIN besteht aus vier Ziffern.", "The PIN has four digits."));
      if (!name) throw new Error(t("Bitte einen Spielernamen eingeben.", "Please enter a player name."));
      let result;
      try {
        result = await request("/public/join", { method: "POST", body: JSON.stringify({ id: $("join-id-display").textContent, pin: $("quiz-pin").value, name }) });
      } catch (err) {
        if (err.status === 403) { $("quiz-pin").value = ""; $("quiz-pin").focus(); }
        throw err;
      }
      location.assign(`/play/${result.quiz}`);
    }));
    $("change-id").addEventListener("click", () => { clearError(); $("quiz-pin").value = ""; showStep(false); });
    if (qid) {
      try { nextStep(); } catch { showStep(false); }
    }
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
  // Display only: stored times, ranking and tie-breaks keep full precision.
  const formatTime = (ms) => ms == null ? "—" : `${(ms / 1000).toLocaleString(lang, { minimumFractionDigits: 1, maximumFractionDigits: 1 })} s`;
  // Gold, silver and bronze for places 1–3, shared by every participant of a tied place.
  const medal = (rank) => {
    if (!(rank >= 1 && rank <= 3)) return undefined;
    const img = node("img", undefined, "medal");
    img.src = `/assets/medal-${rank}.svg`;
    img.width = img.height = 28;
    img.alt = img.title = `${t("Platz", "Place")} ${rank}`;
    return img;
  };
  const setLabel = (b, text) => {
    b.querySelector(".label").textContent = text;
    b.title = text;
    b.setAttribute("aria-label", text);
  };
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
    overviewInfo = info;
    $("game-panel").hidden = false;
    $("game-title").textContent = info.title;
    $("overview-images").textContent = info.image_count;
    $("overview-persons").textContent = info.person_count;
    $("overview-players").textContent = `${info.player_count} / ${info.max_players}`;
    $("overview-short-id").textContent = info.short_id;
    document.querySelectorAll("[data-join-link]").forEach((a) => {
      a.href = info.join_url;
      a.textContent = info.join_url.replace(/^https?:\/\//, "");
    });
    $("bonus-rules").textContent = t(`Richtig geraten: 1000 Punkte plus bis zu 500 Zeitbonus. Der Bonus sinkt innerhalb von ${info.bonus_seconds} Sekunden auf 0.`,
      `Correct guess: 1000 points plus up to 500 speed bonus. The bonus decreases to 0 over ${info.bonus_seconds} seconds.`);
    const phaseText = {
      lobby: state?.waiting_for_release
        ? t("Eine Bildrunde läuft bereits. Du wartest auf die nächste Freigabe.", "A picture round is running. You are waiting for the next release.")
        : "",
      question: t("Das Quiz läuft bereits.", "The quiz is already running."),
      revealed: t("Die aktuelle Runde ist aufgelöst.", "The current round has been revealed."),
      skipped: t("Die nächste Runde startet bald.", "The next round will start soon."),
      finished: t("Dieses Quiz ist beendet.", "This quiz has finished.")
    };
    $("overview-phase").textContent = phaseText[info.phase];
    $("overview-phase").hidden = !$("overview-phase").textContent;
    if (!moderator) {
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
  const leave = () => {
    source?.close();
    location.assign(overviewInfo?.short_id ? `/q/${overviewInfo.short_id}` : "/");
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
      setLabel(toggle, useOriginal ? t("Bild mit Stickern anzeigen", "Show picture with stickers") : t("Original anzeigen", "Show original"));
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
  // Short overview of the resolved round: the fastest correct guesses. There is no running total before the awards.
  const renderSummary = () => {
    const summary = state.summary;
    $("round-summary").hidden = !summary || state.phase !== "revealed" || !entered || $("round-panel").hidden;
    if (!summary) return;
    $("summary-count").textContent = t(`${summary.correct} von ${summary.total} richtig`, `${summary.correct} of ${summary.total} correct`);
    const own = state.own_name;
    $("summary-top").replaceChildren(...(summary.top.length ? summary.top.map((row) => {
      const item = node("li", undefined, row.name === own && !moderator ? "own" : "");
      item.append(node("span", `${row.rank}.`, "summary-rank"), node("strong", row.name, "summary-name"),
        node("span", formatTime(row.elapsed_ms), "summary-time"), node("span", `${row.points} ${t("Punkte", "points")}`, "summary-points"));
      return item;
    }) : [node("li", t("Niemand hat richtig getippt.", "Nobody guessed correctly."), "summary-empty")]));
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
        const platform = node("div", undefined, "podium-platform");
        platform.append(...(rows.length ? [medal(rank)] : []), node("span", `#${rank}`));
        step.append(people, platform);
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
      const rank = node("td", undefined, "rank-cell");
      const place = finale ? medal(row.rank) : undefined;
      rank.append(...(place ? [place] : []), node("span", String(row.rank)));
      tr.append(rank);
      [row.name, row.hits, row.hits ? formatTime(row.time_ms) : "—",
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
      player_count: state.total, joined: !!state.own_id, player_name: state.own_name, bonus_seconds: state.bonus_seconds });
    const onOverview = !entered || state.phase === "lobby";
    $("quiz-overview").hidden = !onOverview;
    $("show-overview").hidden = onOverview || moderator;
    if (!onOverview) $("round-label").textContent = `${t("Runde", "Round")} ${state.round_no} / ${state.round_count}`;
    $("view-badge").hidden = onOverview || !state.view_round;
    $("view-badge").textContent = t("Rückblick · nur Ansicht, keine Wertung", "Review · view only, no scoring");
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
    renderSummary();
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
              if (err.status === 401) leave();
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
      : state.phase === "skipped" && state.view_round ? t("Diese Runde wurde ohne Auflösung übersprungen und nicht gewertet.", "This round was skipped without a reveal and not scored.")
        : state.phase === "skipped" ? t("Runde übersprungen. Warte auf die nächste Runde.", "Round skipped. Waiting for the next round.")
        : t("Quiz beendet – danke fürs Mitspielen!", "Quiz finished – thanks for playing!");
    $("score-panel").hidden = onOverview || state.phase !== "finished";
    $("score-title").textContent = t("Siegerehrung · Treffer vor Tempo", "Awards · accuracy before speed");
    const report = $("download-report");
    if (report && !report.dataset.busy) {
      report.disabled = !state.finale?.complete;
      report.title = state.finale?.complete ? t("Abschlussbericht als PDF mit Seitenzahlen herunterladen", "Download the final report as a PDF with page numbers") : t("Nach der Siegerehrung verfügbar", "Available after the awards");
    }
    renderScores();
    document.querySelectorAll("[data-control]").forEach((b) => {
      const action = b.dataset.control;
      const resolved = ["revealed", "skipped"].includes(state.phase);
      b.disabled = action === "start" ? state.phase !== "lobby"
        : action === "reveal-result" ? state.phase !== "finished" || !state.finale || state.finale.complete
        : action === "back" ? !resolved || state.round_no <= 1
        : action === "restart" ? state.round_no === 0 || !!state.view_round
        : action === "reset" ? state.round_no === 0
        : action === "reveal" ? state.phase !== "question"
          : action === "next" ? !["question", "revealed", "skipped"].includes(state.phase)
            : state.phase === "finished";
      if (action === "next") setLabel(b, state.finale_pending ? t("Zum Finale", "Start awards") : t("Nächstes Bild", "Next picture"));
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
      if (!moderator) { leave(); return; }
      connection(t("Sitzung beendet", "Session ended"), "error");
      error(new Error(t("Sitzung beendet oder Quiz gelöscht. Bitte neu beitreten.", "Session ended or quiz deleted. Please rejoin.")));
    });
  };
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
  $("download-report")?.addEventListener("click", run(async () => {
    const button = $("download-report"), label = button.textContent;
    if (!state?.finale?.complete || button.dataset.busy) return;
    button.dataset.busy = "1";
    button.disabled = true;
    button.textContent = t("Bericht wird erstellt …", "Creating report …");
    try {
      const response = await fetch(`/admin/api/quizzes/${qid}/report.pdf`, { credentials: "same-origin", cache: "no-store" });
      if (!response.ok) {
        const data = await response.json().catch(() => ({}));
        throw new Error(data.error || t("Bericht konnte nicht erstellt werden", "The report could not be created"));
      }
      const name = /filename="([^"]+)"/.exec(response.headers.get("Content-Disposition") || "")?.[1] || "quiz-bericht.pdf";
      const url = URL.createObjectURL(await response.blob());
      const link = Object.assign(document.createElement("a"), { href: url, download: name });
      document.body.append(link);
      link.click();
      link.remove();
      setTimeout(() => URL.revokeObjectURL(url), 60000);
    } finally {
      delete button.dataset.busy;
      button.textContent = label;
      button.disabled = !state?.finale?.complete;
    }
  }));
  document.querySelectorAll("[data-control]").forEach((b) => b.addEventListener("click", run(async () => {
    // The server decides what "next picture" means: skip an unresolved round, step forward in a review, or start the next round.
    const skipping = b.dataset.control === "next" && state?.phase === "question";
    if (skipping && !confirm(t("Runde ohne Auflösung überspringen?", "Skip this round without a reveal?"))) return;
    if (b.dataset.control === "restart" && !confirm(t("Aktuelle Runde neu starten? Alle Tipps und Punkte dieser Runde werden gelöscht.", "Restart this round? Its guesses and points will be deleted."))) return;
    if (b.dataset.control === "reset" && !confirm(t("Gesamtes Quiz zurücksetzen? Alle Antworten und Punkte werden gelöscht. Teilnehmer bleiben in der Lobby.", "Reset the entire quiz? All answers and points will be deleted. Participants remain in the lobby."))) return;
    const bare = state?.uncovered_images || 0;
    if (b.dataset.control === "start" && bare > 0 && !confirm(bare === 1
      ? t("1 Bild ohne Abdeckung – trotzdem starten?", "1 picture without coverage – start anyway?")
      : t(`${bare} Bilder ohne Abdeckung – trotzdem starten?`, `${bare} pictures without coverage – start anyway?`))) return;
    if (b.dataset.control === "stop" && !confirm(t("Quiz endgültig beenden?", "Finish the quiz permanently?"))) return;
    b.disabled = true;
    try {
      draw(await request(`${base}/control/${b.dataset.control === "next" ? "advance" : b.dataset.control}`, { method: "POST", headers: { "X-CSRF-Token": csrf } }));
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
    try { updateOverview(await request(publicBase)); }
    catch (err) {
      // Without a participation there is nothing to see here; joining starts on the home page.
      if (!moderator && err.status === 404) { location.replace("/"); return; }
      throw err;
    }
    connection(t("Verbinde …", "Connecting …"));
    draw(await request(base + "/state"));
    connect();
  })();
})();
