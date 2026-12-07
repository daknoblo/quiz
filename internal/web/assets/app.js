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
    const details = node("div", undefined, "quiz-card-details");
    details.append(node("h2", q.title));
    details.append(node("p", Number.isInteger(q.image_count)
      ? `${q.image_count} ${t("Bilder", "pictures")} · ${q.player_count} / ${q.max_players} ${t("Teilnehmende", "players")}`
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
    const refresh = async () => {
      const quizzes = await request("/public/quizzes");
      const cards = quizzes.map((q) => quizCard(q, t("Mitspielen →", "Join →"), `/play/${q.id}`));
      $("quiz-list").replaceChildren(...(cards.length ? cards : [node("p", t("Noch kein Quiz geöffnet. Der Admin gibt es hier frei.", "No quiz is open yet. Your host will open one here."), "muted")]));
    };
    $("refresh-quizzes").addEventListener("click", run(refresh));
    run(refresh)();
    return;
  }
  if (!["play", "moderate"].includes(mode)) return;
  const moderator = mode === "moderate";
  const publicBase = `/public/quizzes/${qid}`;
  const base = moderator ? `/moderate/${qid}` : publicBase;
  let state, source, csrf, overviewInfo, offset = 0, pending = false, pendingChoice;
  let entered = true;
  let lastSync = Date.now();
  const choices = new Map();
  if (!moderator) {
    const fragment = new URLSearchParams(location.hash.slice(1));
    if (fragment.has("pin")) {
      $("quiz-pin").value = fragment.get("pin");
      fragment.delete("pin");
      const clean = new URL(location.href);
      clean.hash = fragment.toString();
      history.replaceState(history.state, "", clean);
    }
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
    overviewInfo = info;
    $("game-panel").hidden = false;
    $("game-title").textContent = info.title;
    $("overview-images").textContent = info.image_count;
    $("overview-persons").textContent = info.person_count;
    $("overview-players").textContent = `${info.player_count} / ${info.max_players}`;
    $("live-player-count").textContent = `${t("Aktuell dabei", "Currently joined")}: ${info.player_count}`;
    $("bonus-rules").textContent = t(`Richtig geraten: 1000 Punkte plus bis zu 500 Zeitbonus. Der Bonus sinkt innerhalb von ${info.bonus_seconds} Sekunden auf 0.`,
      `Correct guess: 1000 points plus up to 500 speed bonus. The bonus decreases to 0 over ${info.bonus_seconds} seconds.`);
    const available = info.open && info.phase !== "finished" && info.player_count < info.max_players;
    const phaseText = {
      lobby: state?.waiting_for_release
        ? t("Eine Bildrunde läuft bereits. Du wartest auf die nächste Freigabe.", "A picture round is running. You are waiting for the next release.")
        : t("Das Quiz wurde noch nicht gestartet.", "The quiz has not started yet."),
      question: t("Das Quiz läuft bereits. Nach dem Beitritt wartest du auf die nächste Bildfreigabe.", "The quiz is running. After joining, wait for the next picture release."),
      revealed: t("Die aktuelle Runde ist aufgelöst.", "The current round has been revealed."),
      skipped: t("Die nächste Runde startet bald.", "The next round will start soon."),
      finished: t("Dieses Quiz ist beendet.", "This quiz has finished.")
    };
    $("overview-phase").textContent = !info.joined && !moderator && !available && info.phase !== "finished"
      ? t("Derzeit ist kein Beitritt möglich: Das Quiz ist geschlossen oder voll.", "Joining is currently unavailable: the quiz is closed or full.")
      : phaseText[info.phase];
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
    updateOverview({ ...overviewInfo, joined: false, player_name: "" });
  };
  const draw = (next) => {
    if (state?.round_id !== next.round_id && next.phase === "question") rememberEntry(true);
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
    $("players").replaceChildren(...state.players.map((name) => node("li", name)));
    const roundVisible = !onOverview && ["question", "revealed"].includes(state.phase);
    $("round-panel").hidden = !roundVisible;
    if (roundVisible && state.image_url) {
      if ($("game-image").getAttribute("src") !== state.image_url) $("game-image").src = state.image_url;
    } else $("game-image").removeAttribute("src");
    $("companion").textContent = state.text || "";
    $("companion").hidden = !state.text;
    $("guess-count").hidden = !roundVisible;
    $("guess-count").textContent = `${state.guessed} / ${state.total} ${t("haben getippt", "have guessed")}`;
    $("timer").hidden = $("timer-caption").hidden = !roundVisible || state.phase !== "question";
    const selected = state.options.find((option) => option.key === (pendingChoice || state.own_choice));
    $("answer-status").textContent = moderator ? t("Namensauswahl der Teilnehmenden · du moderierst ohne eigenen Tipp", "Participant choices · you are moderating without guessing")
      : selected ? `${t("Dein Tipp", "Your guess")}: ${selected.name} · ${pending ? t("wird gespeichert …", "saving …") : t("gespeichert ✓", "saved ✓")}`
        : t("Noch kein Name ausgewählt", "No name selected yet");
    $("answer-status").classList.toggle("has-selection", !!selected && !moderator);
    $("reveal-panel").hidden = !state.reveal || state.phase !== "revealed";
    $("solution").textContent = state.reveal ? `${t("Das ist", "This is")} ${state.reveal.name}` : "";
    $("correctness").textContent = state.reveal && !moderator ? (state.reveal.correct ? t("Richtig geraten!", "Correct guess!") : t("Falsch geraten oder kein Tipp.", "Incorrect guess or no guess.")) : "";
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
    $("phase-message").hidden = onOverview || !["skipped", "finished"].includes(state.phase);
    $("phase-message").textContent = state.phase === "skipped" ? t("Runde übersprungen. Warte auf die nächste Runde.", "Round skipped. Waiting for the next round.") : t("Quiz beendet – danke fürs Mitspielen!", "Quiz finished – thanks for playing!");
    $("score-panel").hidden = onOverview || !["revealed", "skipped", "finished"].includes(state.phase);
    $("score-title").textContent = state.phase === "finished" ? t("Endstand · Treffer vor Tempo", "Final standings · accuracy before speed") : t("Zwischenstand · Top 10 + dein Platz", "Standings · top 10 + your place");
    $("standings").replaceChildren(...state.standings.map((row) => {
      const tr = node("tr", undefined, row.participant_id === state.own_id ? "own" : "");
      [row.rank, row.name, row.points, row.hits, `${(row.time_ms / 1000).toFixed(2)} s`].forEach((v) => tr.append(node("td", String(v))));
      return tr;
    }));
    $("podium").replaceChildren(...(state.phase === "finished" ? state.standings.filter((r) => r.rank <= 3).map((r) => {
      const card = node("article", undefined, "card");
      card.append(node("p", `#${r.rank}`, "eyebrow"), node("strong", r.name), node("p", `${r.hits} ${t("Treffer", "hits")} · ${r.points} ${t("Punkte", "points")}`));
      return card;
    }) : []));
    document.querySelectorAll("[data-control]").forEach((b) => {
      const action = b.dataset.control;
      b.disabled = action === "start" ? state.phase !== "lobby"
        : ["restart", "reset"].includes(action) ? state.round_no === 0
        : ["reveal", "skip"].includes(action) ? state.phase !== "question"
          : action === "next" ? !["revealed", "skipped"].includes(state.phase)
            : state.phase === "finished";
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
    await request(publicBase + "/join", { method: "POST", body: JSON.stringify({ name: $("player-name").value.trim(), pin: $("quiz-pin").value }) });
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
  document.querySelectorAll("[data-control]").forEach((b) => b.addEventListener("click", run(async () => {
    if (b.dataset.control === "restart" && !confirm(t("Aktuelle Runde neu starten? Alle Tipps und Punkte dieser Runde werden gelöscht.", "Restart this round? Its guesses and points will be deleted."))) return;
    if (b.dataset.control === "reset" && !confirm(t("Gesamtes Quiz zurücksetzen? Alle Antworten und Punkte werden gelöscht. Teilnehmende bleiben in der Lobby.", "Reset the entire quiz? All answers and points will be deleted. Participants remain in the lobby."))) return;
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
