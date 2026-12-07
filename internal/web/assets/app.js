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
    const details = node("div", undefined, "quiz-card-details");
    details.append(node("h2", q.title));
    details.append(node("p", Number.isInteger(q.image_count)
      ? `${q.image_count} ${t("Bilder", "pictures")} · ${q.player_count} / ${q.max_players} ${t("Teilnehmende", "players")}`
      : (q.open ? t("Geöffnet", "Open") : t("Geschlossen", "Closed")), "muted"));
    const qr = node("img", undefined, "quiz-card-qr");
    qr.src = `/public/quizzes/${q.id}/qr`;
    qr.alt = `${t("QR-Code zum Beitreten", "QR code to join")}: ${q.title}`;
    qr.width = qr.height = 128;
    qr.loading = "lazy";
    card.append(details, qr, link(action, href, "button quiz-action"));
    return card;
  };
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
  let entered = moderator || history.state?.quizEntered === qid;
  let lastSync = Date.now();
  const choices = new Map();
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
    const left = Math.max(0, Math.ceil((state.started_at + 60000 - (Date.now() + offset)) / 1000));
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
    const available = info.open && info.phase !== "finished" && info.player_count < info.max_players;
    const phaseText = {
      lobby: t("Das Quiz wurde noch nicht gestartet.", "The quiz has not started yet."),
      question: t("Das Quiz läuft bereits. Du kannst in die aktuelle Runde einsteigen.", "The quiz is already running. You can enter the current round."),
      revealed: t("Die aktuelle Runde ist aufgelöst.", "The current round has been revealed."),
      skipped: t("Die nächste Runde startet bald.", "The next round will start soon."),
      finished: t("Dieses Quiz ist beendet.", "This quiz has finished.")
    };
    $("overview-phase").textContent = !info.joined && !moderator && !available && info.phase !== "finished"
      ? t("Derzeit ist kein Beitritt möglich: Das Quiz ist geschlossen oder voll.", "Joining is currently unavailable: the quiz is closed or full.")
      : phaseText[info.phase];
    if (!moderator) {
      $("join-panel").hidden = info.joined || !available;
      $("entry-actions").hidden = !info.joined || entered;
      $("joined-as").textContent = info.joined ? `${t("Du spielst als", "You are playing as")} ${info.player_name}` : "";
    }
    $("lobby-status").hidden = info.phase !== "lobby" || (!moderator && (!info.joined || !entered));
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
    if (state?.round_id !== next.round_id) $("person-filter").value = "";
    state = next;
    offset = state.server_time - Date.now();
    updateOverview({ ...overviewInfo, title: state.title, phase: state.phase,
      image_count: state.round_count, person_count: state.options.length,
      player_count: state.total, joined: !!state.own_id, player_name: state.own_name });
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
    await request(publicBase + "/join", { method: "POST", body: JSON.stringify({ name: $("player-name").value.trim() }) });
    rememberEntry(false);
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
