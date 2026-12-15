"use strict";
(() => {
  const { t, $, node, error, clearError, run, request, button, quizCard } = window.QuizUI;
  const qid = document.body.dataset.quiz;
  const base = `/admin/api/quizzes/${qid}`;
  let csrf, quiz, dragging, editor;
  let saveQueue = Promise.resolve();
  const saves = new Map();
  const api = (path, method = "GET", data) => request(path, {
    method, headers: { "X-CSRF-Token": csrf },
    body: data === undefined ? undefined : (data instanceof FormData ? data : JSON.stringify(data))
  });
  const saveStatus = () => {
    const jobs = [...saves.values()];
    const failed = jobs.some((job) => job.failure);
    const pending = jobs.some((job) => job.dirty || job.running);
    ["settings-status", "autosave-status"].forEach((id) => {
      if (!$(id)) return;
      $(id).className = failed ? "save-error" : pending ? "muted" : "success";
      $(id).textContent = failed ? t("Nicht gespeichert. Eingaben korrigieren oder erneut bearbeiten.", "Not saved. Correct or edit the input again.")
        : pending ? t("Änderungen werden gespeichert …", "Saving changes …")
          : t("Alle Änderungen gespeichert.", "All changes saved.");
    });
  };
  const commit = (job) => {
    clearTimeout(job.timer);
    if (!job.dirty || job.queuedVersion === job.version) return;
    const version = job.version, work = job.work;
    job.queuedVersion = version;
    saveQueue = saveQueue.then(async () => {
      job.running = true;
      saveStatus();
      try {
        await work();
        if (version === job.version) {
          job.dirty = false;
          job.failure = undefined;
        }
      } catch (err) {
        job.failure = err;
        error(err);
      } finally {
        job.running = false;
        saveStatus();
      }
    });
  };
  const schedule = (key, work, immediate = false) => {
    const job = saves.get(key) || { version: 0 };
    clearTimeout(job.timer);
    Object.assign(job, { version: job.version + 1, work, dirty: true, failure: undefined });
    saves.set(key, job);
    clearError();
    saveStatus();
    if (immediate) commit(job);
    else job.timer = setTimeout(() => commit(job), 350);
  };
  const flushSaves = async () => {
    saves.forEach(commit);
    await saveQueue;
    const failed = [...saves.values()].find((job) => job.failure);
    if (failed) throw failed.failure;
  };
  window.QuizUI.beforeShare = flushSaves;
  const validField = (input) => {
    if (!input.checkValidity()) throw new Error(t("Bitte Eingabe prüfen: ", "Please check input: ") + input.validationMessage);
  };
  const bindSave = (input, key, work, immediate = false) => {
    input.addEventListener(immediate ? "change" : "input", () => schedule(key, async () => { validField(input); await work(); }, immediate));
    input.addEventListener("blur", () => { const job = saves.get(key); if (job) commit(job); });
  };
  window.addEventListener("beforeunload", (event) => {
    if ([...saves.values()].some((job) => job.dirty || job.running)) { event.preventDefault(); event.returnValue = ""; }
  });
  const updateShare = async () => {
    const share = await api(base + "/share");
    $("admin-short-id").textContent = share.short_id;
    $("admin-pin").textContent = share.pin;
    document.querySelectorAll("[data-join-link]").forEach((a) => { a.href = share.url; a.removeAttribute("aria-disabled"); });
  };
  const size = (bytes) => {
    const units = ["B", "KB", "MB", "GB", "TB"];
    let value = bytes, unit = 0;
    while (value >= 1024 && unit < units.length - 1) { value /= 1024; unit++; }
    return `${value.toLocaleString(document.documentElement.lang, { maximumFractionDigits: unit === 0 ? 0 : 1 })} ${units[unit]}`;
  };
  const renderStats = (s) => {
    const count = (n) => n.toLocaleString(document.documentElement.lang);
    const items = [
      [t("Quizze", "Quizzes"), count(s.quizzes), `${count(s.finished)} ${t("beendet", "finished")} · ${count(s.running)} ${t("laufend", "running")} · ${count(s.not_started)} ${t("nicht gestartet", "not started")}`],
      [t("Bilder", "Pictures"), count(s.images)],
      [t("Personen", "People"), count(s.persons)],
      [t("Teilnehmer", "Participants"), count(s.participants)],
      [t("Gespielte Runden", "Rounds played"), count(s.rounds)],
      [t("Abgegebene Tipps", "Guesses submitted"), count(s.answers)],
      [t("Speicher Bilder", "Picture storage"), size(s.image_bytes), `${count(s.image_files)} ${t("Dateien", "files")}`],
      [t("Datenbank", "Database"), size(s.database_bytes)],
      [t("Speicher gesamt", "Total storage"), size(s.total_bytes)],
      [t("Version", "Version"), s.version, [s.channel, s.commit].filter(Boolean).join(" · ")]
    ];
    $("stats-grid").replaceChildren(...items.map(([label, value, detail]) => {
      const item = node("div", undefined, "stat");
      item.append(node("dt", label), node("dd", value));
      if (detail) item.append(node("small", detail, "muted"));
      return item;
    }));
    $("admin-stats").hidden = false;
  };
  const refresh = async () => {
    if (!qid) {
      api("/admin/api/stats").then(renderStats).catch(() => { $("admin-stats").hidden = true; });
      const quizzes = await api("/admin/api/quizzes");
      $("admin-list").replaceChildren(...quizzes.map((q) => quizCard(q, t("Verwalten →", "Manage →"), `/admin/quizzes/${q.id}`)));
      return;
    }
    quiz = await api(base);
    saves.clear();
    render();
    await updateShare();
  };
  const mutate = async (work) => {
    await flushSaves();
    $("admin-shell").inert = true;
    try { await work(); await refresh(); }
    finally { $("admin-shell").inert = false; }
  };
  const reorder = (ids) => mutate(() => api(base + "/content/order", "PUT", { ids }));
  const nameWarning = (text, person) => person?.name.toLocaleLowerCase().split(/\s+/).some((part) => text.toLocaleLowerCase().includes(part));
  const renderParticipants = () => {
    $("participant-count").textContent = quiz.participants.length;
    $("participant-list").replaceChildren(...quiz.participants.map((p) => {
      const row = node("div", undefined, "row spread participant-row");
      row.append(node("span", p.name), button(t("Entfernen und Namen freigeben", "Remove and release name"), async () => {
        if (!confirm(t("Alle Antworten und Punkte dieser Person löschen?", "Delete all answers and points for this participant?"))) return;
        await mutate(() => api(base + `/participants/${p.id}`, "DELETE"));
      }, "danger"));
      return row;
    }));
  };
  // Pictures can be added until the quiz is finished; new names only while no round is open.
  const renderAdders = () => {
    const finished = quiz.phase === "finished";
    document.querySelectorAll("#add-image-person input, #add-image-person textarea, #add-image-person button").forEach((e) => { e.disabled = finished; });
    document.querySelectorAll("#add-persons textarea, #add-persons button").forEach((e) => { e.disabled = finished || quiz.phase === "question"; });
    document.querySelectorAll("[data-growth]").forEach((e) => { e.disabled = finished; });
  };
  const renderAvailability = () => {
    const locked = quiz.phase !== "lobby";
    $("edit-bonus").disabled = locked;
    $("content-lock").hidden = !locked;
    $("restart-round").disabled = !quiz.current_round;
    $("reset-quiz").disabled = !quiz.current_round;
    $("shuffle-content").disabled = locked || quiz.content_order.length < 2;
    $("save-stickers").disabled = locked;
    renderAdders();
    document.querySelectorAll("#image-list .photo-card").forEach((card, index) => {
      card.draggable = !locked;
      card.querySelectorAll("input:not([type=file]),textarea,button").forEach((e) => { e.disabled = locked; });
      card.querySelector("[data-order-up]").disabled = locked || index === 0;
      card.querySelector("[data-order-down]").disabled = locked || index === quiz.content_order.length - 1;
      card.querySelector("[data-drag-handle]").draggable = !locked;
    });
    document.querySelectorAll("#names-only-list input:not([type=file]), #names-only-list button").forEach((e) => { e.disabled = locked; });
    renderAdders();
  };
  const stickerCount = (image) => image.sticker_count ?? image.stickers.length;
  const svgIcon = (shapes) => {
    const ns = "http://www.w3.org/2000/svg";
    const icon = document.createElementNS(ns, "svg");
    Object.entries({ viewBox: "0 0 24 24", width: 16, height: 16, fill: "none", stroke: "currentColor", "stroke-width": 2, "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true", focusable: "false" })
      .forEach(([k, v]) => icon.setAttribute(k, v));
    shapes.forEach(([tag, attrs]) => {
      const shape = document.createElementNS(ns, tag);
      Object.entries(attrs).forEach(([k, v]) => shape.setAttribute(k, v));
      icon.append(shape);
    });
    return icon;
  };
  const smileIcon = () => svgIcon([["circle", { cx: 12, cy: 12, r: 10 }], ["path", { d: "M8 14s1.5 2 4 2 4-2 4-2" }], ["path", { d: "M9 9h.01M15 9h.01" }]]);
  const warnIcon = () => svgIcon([["path", { d: "M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z" }], ["path", { d: "M12 9v4M12 17h.01" }]]);
  const coverageBadge = (image) => {
    const count = stickerCount(image);
    const badge = node("span", undefined, count ? "coverage-badge covered" : "coverage-badge bare");
    badge.append(count ? smileIcon() : warnIcon(), node("span", count
      ? (count === 1 ? t("1 Sticker", "1 sticker") : t(`${count} Sticker`, `${count} stickers`))
      : t("Keine Abdeckung", "No coverage")));
    return badge;
  };
  const renderCoverage = () => {
    const bare = quiz.images.filter((image) => stickerCount(image) === 0).length;
    const only = $("filter-uncovered").checked;
    const summary = $("coverage-summary");
    summary.className = "coverage-summary " + (bare ? "bare" : "covered");
    summary.replaceChildren(...(quiz.images.length ? [bare ? warnIcon() : smileIcon(), node("span", bare
      ? t(`${bare} von ${quiz.images.length} ${quiz.images.length === 1 ? "Bild" : "Bildern"} ohne Abdeckung`, `${bare} of ${quiz.images.length} ${quiz.images.length === 1 ? "picture" : "pictures"} without coverage`)
      : t(`Alle ${quiz.images.length} ${quiz.images.length === 1 ? "Bild ist" : "Bilder sind"} abgedeckt`, `All ${quiz.images.length} ${quiz.images.length === 1 ? "picture is" : "pictures are"} covered`))]
      : [node("span", t("Noch keine Bilder hochgeladen", "No pictures uploaded yet"))]));
    $("filter-uncovered").disabled = quiz.images.length === 0;
    document.querySelectorAll("#image-list .photo-card").forEach((card) => { card.hidden = only && card.dataset.coverage !== "bare"; });
  };
  const imageInput = (person) => {
    const upload = node("input");
    upload.type = "file"; upload.accept = "image/jpeg,image/png,image/webp";
    upload.dataset.growth = "";
    upload.addEventListener("change", run(async () => {
      const file = upload.files[0];
      if (!file) return;
      if (file.size > 12 * 1024 * 1024) throw new Error(t("Maximal 12 MiB pro Bild", "Maximum 12 MiB per image"));
      upload.disabled = true;
      try {
        const form = new FormData();
        form.append("file", file); form.append("person_id", person.id); form.append("text", "");
        await mutate(() => api(base + "/images", "POST", form));
      } finally { upload.value = ""; upload.disabled = quiz.phase === "finished"; }
    }));
    return upload;
  };
  const personNameInput = (person, className) => {
    const name = node("input", undefined, className);
    name.value = person.name;
    name.maxLength = 80; name.required = true;
    name.dataset.personName = person.id;
    name.setAttribute("aria-label", t("Personenname", "Person name"));
    bindSave(name, "person:" + person.id, async () => {
      quiz = await api(base + `/persons/${person.id}`, "PUT", { name: name.value.trim() });
      document.querySelectorAll(`[data-person-name="${person.id}"]`).forEach((input) => { if (input !== document.activeElement) input.value = name.value.trim(); });
    });
    return name;
  };
  const renderNamesOnly = () => {
    const locked = quiz.phase !== "lobby";
    const withImage = new Set(quiz.images.map((image) => image.person_id));
    const bare = quiz.persons.filter((person) => !withImage.has(person.id));
    $("names-only").hidden = bare.length === 0;
    $("names-only-title").textContent = t(`Weitere Namen – nur als Antwortoption (${bare.length})`, `More names – answer option only (${bare.length})`);
    $("names-only-list").replaceChildren(...bare.map((person) => {
      const item = node("li", undefined, "name-chip");
      item.dataset.person = person.id;
      const pick = node("label", undefined, "button secondary file-button");
      pick.append(node("span", t("Bild hochladen", "Upload picture")), imageInput(person));
      pick.querySelector("input").classList.add("visually-hidden");
      const name = personNameInput(person, "chip-name");
      item.append(name, pick, button(t("Entfernen", "Remove"), async () => {
        if (!confirm(t(`„${name.value}“ entfernen? Die Person ist dann keine Antwortoption mehr.`, `Remove “${name.value}”? They will no longer be an answer option.`))) return;
        await mutate(() => api(base + `/persons/${person.id}`, "DELETE"));
      }, "danger"));
      item.querySelectorAll("input:not([type=file]),button").forEach((e) => { e.disabled = locked; });
      return item;
    }));
  };
  const render = () => {
    const locked = quiz.phase !== "lobby";
    $("edit-title").value = quiz.title;
    $("quiz-open").checked = quiz.open;
    $("edit-pin").value = quiz.pin;
    $("edit-bonus").value = quiz.bonus_seconds;
    $("edit-bonus").disabled = locked;
    $("content-lock").hidden = !locked;
    $("restart-round").disabled = !quiz.current_round;
    $("reset-quiz").disabled = quiz.rounds.length === 0;
    $("shuffle-content").disabled = locked || quiz.content_order.length < 2;
    renderAdders();
    $("image-list").replaceChildren(...quiz.content_order.map((id, index) => {
      const image = quiz.images.find((p) => p.id === id);
      const person = quiz.persons.find((p) => p.id === image.person_id);
      const card = node("article", undefined, "card photo-card");
      card.draggable = !locked;
      card.dataset.entry = id;
      const fields = node("div", undefined, "field-group");
      const name = personNameInput(person, "content-name");
      fields.append(node("h3", `${index + 1}. ${t("Bild", "Picture")}`), name);
      card.dataset.coverage = stickerCount(image) ? "covered" : "bare";
      const thumb = node("img");
      thumb.src = base + `/images/${image.id}/thumbnail`;
      thumb.alt = t("Admin-Vorschau (mit Stickern)", "Admin preview (with stickers)");
      thumb.loading = "lazy";
      const preview = node("div", undefined, "thumb-wrap");
      preview.append(thumb, coverageBadge(image));
      const text = node("textarea");
      text.value = image.text;
      text.maxLength = 2000;
      text.rows = 3;
      text.setAttribute("aria-label", t("Begleittext", "Companion text"));
      const warning = node("p", t("Achtung: Text enthält die Lösung!", "Warning: text contains the solution!"), "warning");
      const warn = () => { warning.hidden = !nameWarning(text.value, quiz.persons.find((p) => p.id === person.id)); };
      text.addEventListener("input", warn);
      name.addEventListener("input", () => { warning.hidden = !nameWarning(text.value, { name: name.value }); });
      warn();
      bindSave(text, "image:" + image.id, async () => { quiz = await api(base + `/images/${image.id}`, "PUT", { person_id: person.id, text: text.value }); });
      fields.append(preview, node("label", t("Begleittext (automatisch gespeichert)", "Caption (saved automatically)")), text, warning);
      const uploadLabel = node("label", t("Zusätzliches Bild für diese Person", "Additional picture for this person"), "upload-label");
      uploadLabel.append(imageInput(person));
      fields.append(uploadLabel);
      const actions = node("div", undefined, "row");
      const up = button("↑", async () => {
        const ids = [...quiz.content_order];
        [ids[index - 1], ids[index]] = [ids[index], ids[index - 1]];
        await reorder(ids);
      });
      up.setAttribute("aria-label", t("Nach oben", "Move up"));
      up.dataset.orderUp = "";
      const down = button("↓", async () => {
        const ids = [...quiz.content_order];
        [ids[index + 1], ids[index]] = [ids[index], ids[index + 1]];
        await reorder(ids);
      });
      down.setAttribute("aria-label", t("Nach unten", "Move down"));
      down.dataset.orderDown = "";
      const handle = node("span", "↕", "drag-handle");
      handle.draggable = !locked;
      handle.dataset.dragHandle = "";
      handle.title = t("Zum Verschieben ziehen", "Drag to reorder");
      actions.append(handle, up, down);
      actions.append(button(t("Sticker bearbeiten", "Edit stickers"), () => openEditor(image)),
        button(t("Bild entfernen", "Remove picture"), async () => {
          if (!confirm(t("Bild endgültig löschen?", "Permanently delete picture?"))) return;
          await mutate(() => api(base + `/images/${image.id}`, "DELETE"));
        }, "danger"));
      card.append(fields, actions);
      card.querySelectorAll("input:not([type=file]),textarea,select,button").forEach((e) => { e.disabled = locked; });
      up.disabled = locked || index === 0;
      down.disabled = locked || index === quiz.content_order.length - 1;
      card.addEventListener("dragstart", (event) => {
        if (locked || (!event.target.closest("[data-drag-handle]") && event.target !== card)) { event.preventDefault(); return; }
        dragging = id;
        event.dataTransfer.effectAllowed = "move";
        event.dataTransfer.setData("text/plain", id);
      });
      card.addEventListener("dragover", (event) => { if (!locked && dragging) event.preventDefault(); });
      card.addEventListener("drop", run(async (event) => {
        if (locked || !dragging || dragging === id) return;
        const ids = quiz.content_order.filter((entry) => entry !== dragging);
        ids.splice(ids.indexOf(id), 0, dragging);
        dragging = undefined;
        await reorder(ids);
      }));
      card.addEventListener("dragend", () => { dragging = undefined; });
      return card;
    }));
    $("person-suggestions").replaceChildren(...quiz.persons.map((person) => node("option", person.name)));
    renderNamesOnly();
    renderParticipants();
    renderAvailability();
    renderCoverage();
  };
  $("filter-uncovered")?.addEventListener("change", () => { if (quiz) renderCoverage(); });
  $("login-form").addEventListener("submit", run(async () => {
    const result = await request("/admin/login", { method: "POST", headers: { "X-CSRF-Token": csrf }, body: JSON.stringify({ password: $("password").value }) });
    $("password").value = "";
    csrf = result.csrf;
    $("login-panel").hidden = true;
    $("admin-shell").hidden = false;
    await refresh();
  }));
  $("logout").addEventListener("click", run(async () => { await flushSaves(); await api("/admin/logout", "POST"); location.assign("/admin"); }));
  $("create-quiz")?.addEventListener("submit", run(async () => {
    const q = await api("/admin/api/quizzes", "POST", { title: $("quiz-title").value.trim() });
    location.assign(`/admin/quizzes/${q.id}`);
  }));
  $("quiz-settings")?.addEventListener("submit", run(flushSaves));
  if (qid) {
    bindSave($("edit-title"), "setting:title", async () => { quiz = await api(base, "PUT", { title: $("edit-title").value.trim() }); });
    bindSave($("edit-pin"), "setting:pin", async () => { quiz = await api(base, "PUT", { pin: $("edit-pin").value }); await updateShare(); });
    bindSave($("edit-bonus"), "setting:bonus", async () => { quiz = await api(base, "PUT", { bonus_seconds: Number($("edit-bonus").value) }); });
    bindSave($("quiz-open"), "setting:open", async () => { quiz = await api(base, "PUT", { open: $("quiz-open").checked }); }, true);
  }
  const reset = async (action) => {
    const message = action === "restart"
      ? t("Aktuelle Bildrunde neu starten? Ihre Antworten und Punkte werden gelöscht, die Uhr beginnt neu.", "Restart this picture round? Its answers and points are deleted and the timer restarts.")
      : t("Gesamtes Quiz zurücksetzen? Alle Antworten und Punkte werden gelöscht; Teilnehmer bleiben in der Lobby.", "Reset the entire quiz? All answers and points are deleted; participants stay in the lobby.");
    if (!confirm(message)) return;
    await mutate(() => api(base + "/control/" + action, "POST"));
  };
  $("restart-round")?.addEventListener("click", run(() => reset("restart")));
  $("reset-quiz")?.addEventListener("click", run(() => reset("reset")));
  $("shuffle-content")?.addEventListener("click", run(() => mutate(() => api(base + "/content/shuffle", "POST"))));
  $("delete-quiz")?.addEventListener("click", run(async () => {
    if (!confirm(t("Wirklich das Quiz mit ALLEN Bildern, Personen, Teilnehmern und Antworten löschen?", "Really delete this quiz and ALL pictures, people, participants and answers?"))) return;
    await flushSaves();
    await api(base + `?confirm=${qid}`, "DELETE"); location.assign("/admin");
  }));
  $("add-image-person")?.addEventListener("submit", run(async () => {
    const file = $("new-image-file").files[0];
    if (!file) return;
    if (file.size > 12 * 1024 * 1024) throw new Error(t("Maximal 12 MiB pro Bild", "Maximum 12 MiB per image"));
    const form = new FormData();
    form.append("person_name", $("new-image-name").value.trim());
    form.append("text", $("new-image-text").value);
    form.append("file", file);
    await mutate(() => api(base + "/images", "POST", form));
    $("add-image-person").reset();
  }));
  $("add-persons")?.addEventListener("submit", run(async () => {
    await mutate(async () => {
      await api(base + "/persons/bulk", "POST", { names: $("person-names").value.split(/\r?\n/).map((v) => v.trim()).filter(Boolean) });
      $("person-names").value = "";
    });
  }));
  setInterval(() => {
    if (qid && quiz && !document.hidden) {
      Promise.all([api(base + "/participants"), request(`/moderate/${qid}/state`)]).then(([players, state]) => {
        quiz.participants = players;
        quiz.phase = state.phase;
        quiz.current_round = state.round_id || "";
        renderParticipants();
        renderAvailability();
      }, error);
    }
  }, 5000);
  const canvas = $("editor-canvas");
  const editorDialog = $("sticker-dialog");
  const editorStage = $("editor-stage");
  let editorFitFrame;
  const fitEditor = () => {
    if (!editor || !editorDialog.open) return;
    const style = getComputedStyle(editorDialog);
    const other = [...editorDialog.children].filter((child) => child !== editorStage && child.getClientRects().length);
    const vertical = parseFloat(style.paddingTop) + parseFloat(style.paddingBottom)
      + parseFloat(style.borderTopWidth) + parseFloat(style.borderBottomWidth);
    const stageBorder = editorStage.offsetHeight - editorStage.clientHeight;
    const availableHeight = parseFloat(style.maxHeight) - vertical
      - other.reduce((sum, child) => sum + child.getBoundingClientRect().height, 0)
      - other.length * parseFloat(style.rowGap) - stageBorder;
    const scale = Math.min(editorStage.clientWidth / canvas.width, Math.max(1, availableHeight) / canvas.height);
    canvas.style.width = `${canvas.width * scale}px`;
    canvas.style.height = `${canvas.height * scale}px`;
    editorStage.style.height = `${canvas.height * scale + stageBorder}px`;
  };
  const scheduleEditorFit = () => {
    if (!editorDialog?.open) return;
    cancelAnimationFrame(editorFitFrame);
    editorFitFrame = requestAnimationFrame(fitEditor);
  };
  if (editorDialog) {
    const observer = new ResizeObserver(scheduleEditorFit);
    observer.observe(editorDialog);
    [...editorDialog.children].filter((child) => child !== editorStage).forEach((child) => observer.observe(child));
    window.addEventListener("resize", scheduleEditorFit);
    window.visualViewport?.addEventListener("resize", scheduleEditorFit);
    editorDialog.addEventListener("close", () => cancelAnimationFrame(editorFitFrame));
  }
  const palette = new Map([...document.querySelectorAll("[data-sticker]")].map((b) =>
    [b.dataset.sticker, { image: b.querySelector("img"), shape: b.dataset.shape }]));
  const drawEditor = () => {
    if (!editor) return;
    const ctx = canvas.getContext("2d");
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    ctx.drawImage(editor.img, 0, 0);
    for (const [index, sticker] of editor.stickers.entries()) {
      const radius = sticker.size * Math.min(canvas.width, canvas.height) / 2;
      const cx = sticker.x * canvas.width, cy = sticker.y * canvas.height;
      const style = palette.get(sticker.kind);
      if (!style) throw new Error(t("Unbekannter Sticker", "Unknown sticker"));
      ctx.drawImage(style.image, cx - radius, cy - radius, radius * 2, radius * 2);
      if (index === editor.selected) {
        ctx.strokeStyle = getComputedStyle(document.documentElement).getPropertyValue("--cp-accent");
        ctx.lineWidth = Math.max(2, canvas.width / 400);
        const height = style.shape === "bar" ? radius * .28 : radius;
        ctx.strokeRect(cx - radius, cy - height, radius * 2, height * 2);
      }
    }
    const selected = editor.stickers[editor.selected];
    $("sticker-size").disabled = !selected;
    $("remove-sticker").disabled = !selected;
    if (selected) $("sticker-size").value = selected.size;
  };
  const openEditor = async (image) => {
    await flushSaves();
    await Promise.all([...palette.values()].map((style) => style.image.decode()));
    const img = new Image();
    img.src = base + `/images/${image.id}/original`;
    await img.decode();
    editor = { image, img, stickers: image.stickers.map((s) => ({ ...s })), selected: -1 };
    canvas.width = img.naturalWidth;
    canvas.height = img.naturalHeight;
    drawEditor();
    editorDialog.showModal();
    fitEditor();
  };
  const addSticker = (kind, x = .5, y = .5) => {
    if (!editor || editor.stickers.length >= 32) { error(new Error(t("Maximal 32 Sticker", "Maximum 32 stickers"))); return; }
    editor.stickers.push({ kind, x, y, size: .3 });
    editor.selected = editor.stickers.length - 1;
    drawEditor();
  };
  document.querySelectorAll("[data-sticker]").forEach((b) => {
    b.addEventListener("click", () => addSticker(b.dataset.sticker));
    b.addEventListener("dragstart", (event) => event.dataTransfer.setData("application/quiz-sticker", b.dataset.sticker));
  });
  $("compact-sticker")?.addEventListener("change", (event) => {
    if (palette.has(event.target.value)) addSticker(event.target.value);
    event.target.value = "";
  });
  const position = (event) => {
    const box = canvas.getBoundingClientRect();
    return { x: Math.max(0, Math.min(1, (event.clientX - box.left) / box.width)), y: Math.max(0, Math.min(1, (event.clientY - box.top) / box.height)) };
  };
  canvas?.addEventListener("dragover", (event) => event.preventDefault());
  canvas?.addEventListener("drop", (event) => {
    event.preventDefault();
    const kind = event.dataTransfer.getData("application/quiz-sticker");
    if (palette.has(kind)) { const p = position(event); addSticker(kind, p.x, p.y); }
  });
  canvas?.addEventListener("pointerdown", (event) => {
    const p = position(event);
    editor.selected = -1;
    for (let i = editor.stickers.length - 1; i >= 0; i--) {
      const s = editor.stickers[i];
      const radius = s.size * Math.min(canvas.width, canvas.height) / 2;
      const dx = Math.abs((p.x - s.x) * canvas.width), dy = Math.abs((p.y - s.y) * canvas.height);
      const shape = palette.get(s.kind).shape;
      const hit = shape === "bar" ? dx <= radius && dy <= radius * .28
        : shape === "square" ? dx <= radius && dy <= radius : Math.hypot(dx, dy) <= radius;
      if (hit) { editor.selected = i; break; }
    }
    if (editor.selected >= 0) {
      const s = editor.stickers[editor.selected];
      editor.drag = { dx: s.x - p.x, dy: s.y - p.y };
      canvas.setPointerCapture(event.pointerId);
    }
    drawEditor();
  });
  canvas?.addEventListener("pointermove", (event) => {
    if (!editor?.drag) return;
    const p = position(event), s = editor.stickers[editor.selected];
    s.x = Math.max(0, Math.min(1, p.x + editor.drag.dx));
    s.y = Math.max(0, Math.min(1, p.y + editor.drag.dy));
    drawEditor();
  });
  ["pointerup", "pointercancel", "lostpointercapture"].forEach((name) => canvas?.addEventListener(name, () => { if (editor) editor.drag = undefined; }));
  $("sticker-size")?.addEventListener("input", () => {
    if (editor?.stickers[editor.selected]) { editor.stickers[editor.selected].size = Number($("sticker-size").value); drawEditor(); }
  });
  $("remove-sticker")?.addEventListener("click", () => { editor.stickers.splice(editor.selected, 1); editor.selected = -1; drawEditor(); });
  $("close-editor")?.addEventListener("click", () => $("sticker-dialog").close());
  $("save-stickers")?.addEventListener("click", run(async () => {
    await mutate(async () => {
      await api(base + `/images/${editor.image.id}/stickers`, "PUT", { stickers: editor.stickers });
      $("sticker-dialog").close();
    });
  }));
  run(async () => {
    const info = await request("/admin/session");
    csrf = info.csrf;
    $("login-panel").hidden = info.authenticated;
    $("admin-shell").hidden = !info.authenticated;
    if (info.authenticated) await refresh();
  })();
})();
