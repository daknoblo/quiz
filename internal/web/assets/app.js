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
  window.QuizUI = { t, $, node, error, clearError, run, request, button, link };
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
      const cards = quizzes.map((q) => {
        const card = node("article", undefined, "card");
        card.append(node("h2", q.title), link(t("Mitspielen →", "Join →"), `/play/${q.id}`, "button"));
        return card;
      });
      $("quiz-list").replaceChildren(...(cards.length ? cards : [node("p", t("Noch kein Quiz geöffnet. Der Admin gibt es hier frei.", "No quiz is open yet. Your host will open one here."), "muted")]));
    };
    $("refresh-quizzes").addEventListener("click", run(refresh));
    run(refresh)();
    return;
  }
  if (!["play", "moderate", "present"].includes(mode)) return;
  const base = `/public/quizzes/${qid}`;
  let state, source, csrf, offset = 0, pending = false;
  const choices = new Map();
  const connection = (message) => { $("connection").textContent = message; };
  const clock = () => {
    if (!state || state.phase !== "question") { $("countdown").textContent = ""; return; }
    const left = Math.max(0, Math.ceil((state.started_at + 60000 - (Date.now() + offset)) / 1000));
    $("countdown").textContent = left > 0 ? `${Math.floor(left / 60)}:${String(left % 60).padStart(2, "0")}` : t("0:00 · ohne Zeitbonus", "0:00 · no speed bonus");
  };
  const filter = () => {
    const text = ($("person-filter")?.value || "").toLocaleLowerCase(lang);
    choices.forEach((b) => { b.hidden = !b.textContent.toLocaleLowerCase(lang).includes(text); });
  };
  const draw = (next) => {
    if (state?.round_id !== next.round_id && $("person-filter")) $("person-filter").value = "";
    state = next;
    offset = state.server_time - Date.now();
    $("join-panel").hidden = true;
    $("game-panel").hidden = false;
    $("game-title").textContent = state.title;
    $("round-label").textContent = state.phase === "lobby" ? t("Lobby", "Lobby") : `${t("Runde", "Round")} ${state.round_no} / ${state.round_count}`;
    $("lobby").hidden = state.phase !== "lobby";
    $("players").replaceChildren(...state.players.map((name) => node("li", name)));
    $("round-panel").hidden = !["question", "revealed"].includes(state.phase);
    if (state.image_url && $("game-image").getAttribute("src") !== state.image_url) $("game-image").src = state.image_url;
    if (!state.image_url) $("game-image").removeAttribute("src");
    $("companion").textContent = state.text || "";
    $("guess-count").textContent = `${state.guessed} / ${state.total} ${t("haben getippt", "have guessed")}`;
    $("answer-status").textContent = state.phase === "question" && state.own_choice ? t("Tipp gespeichert · änderbar", "Guess saved · editable") : "";
    $("reveal-panel").hidden = !state.reveal || state.phase !== "revealed";
    $("solution").textContent = state.reveal ? `${t("Das ist", "This is")} ${state.reveal.name}` : "";
    $("correctness").textContent = state.reveal && mode === "play" ? (state.reveal.correct ? t("Richtig geraten!", "Correct guess!") : t("Falsch geraten oder kein Tipp.", "Incorrect guess or no guess.")) : "";
    if (mode === "play") {
      $("answer-panel").hidden = state.phase !== "question";
      for (const option of state.options) {
        let b = choices.get(option.key);
        if (!b) {
          b = button(option.name, async () => {
            if (pending || state.phase !== "question") return;
            pending = true;
            draw(state);
            try {
              await request(base + "/answers", { method: "POST", body: JSON.stringify({ round_id: state.round_id, choice: option.key }) });
              draw(await request(base + "/state"));
            } finally { pending = false; draw(state); }
          }, "choice");
          choices.set(option.key, b);
          $("choices").append(b);
        }
        b.setAttribute("aria-pressed", String(state.own_choice === option.key));
        b.disabled = pending || state.phase !== "question";
      }
      filter();
    }
    $("phase-message").hidden = !["skipped", "finished"].includes(state.phase);
    $("phase-message").textContent = state.phase === "skipped" ? t("Runde übersprungen. Warte auf die nächste Runde.", "Round skipped. Waiting for the next round.") : t("Quiz beendet – danke fürs Mitspielen!", "Quiz finished – thanks for playing!");
    $("score-panel").hidden = !["revealed", "skipped", "finished"].includes(state.phase);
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
    source.addEventListener("open", () => connection(t("Live verbunden", "Live connected")));
    source.addEventListener("state", (event) => {
      try { draw(JSON.parse(event.data)); } catch (err) { error(err); }
    });
    source.addEventListener("error", () => connection(t("Verbindung unterbrochen · verbinde erneut …", "Connection lost · reconnecting …")));
    source.addEventListener("revoked", () => {
      source.close();
      $("game-panel").hidden = true;
      error(new Error(t("Sitzung beendet oder Quiz gelöscht. Bitte neu beitreten.", "Session ended or quiz deleted. Please rejoin.")));
      if (mode === "play") $("join-panel").hidden = false;
    });
  };
  $("join-form").addEventListener("submit", run(async () => {
    await request(base + "/join", { method: "POST", body: JSON.stringify({ name: $("player-name").value.trim() }) });
    draw(await request(base + "/state"));
    connect();
  }));
  $("person-filter")?.addEventListener("input", filter);
  document.querySelectorAll("[data-control]").forEach((b) => b.addEventListener("click", run(async () => {
    if (b.dataset.control === "stop" && !confirm(t("Quiz endgültig beenden?", "Finish the quiz permanently?"))) return;
    b.disabled = true;
    try {
      await request(`/admin/api/quizzes/${qid}/control/${b.dataset.control}`, { method: "POST", headers: { "X-CSRF-Token": csrf } });
      draw(await request(base + "/state"));
    } finally { if (state) draw(state); }
  })));
  window.addEventListener("pagehide", () => source?.close());
  setInterval(clock, 250);
  run(async () => {
    if (mode !== "play") {
      const info = await request("/admin/session");
      if (!info.authenticated) { location.assign("/admin"); return; }
      csrf = info.csrf;
    }
    try {
      draw(await request(base + "/state"));
      connect();
    } catch (err) {
      if (err.status !== 401 || mode !== "play") throw err;
      $("join-panel").hidden = false;
    }
  })();
})();
