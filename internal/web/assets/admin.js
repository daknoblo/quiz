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
    $("share-link").value = share.url;
    document.querySelectorAll("[data-join-link]").forEach((a) => { a.href = share.url; a.removeAttribute("aria-disabled"); });
    $("admin-qr").src = `/public/quizzes/${qid}/qr?include_pin=1&v=${Date.now()}`;
  };
  const refresh = async () => {
    if (!qid) {
      const quizzes = await api("/admin/api/quizzes");
      $("admin-list").replaceChildren(...quizzes.map((q) => quizCard(q, t("Verwalten →", "Manage →"), `/admin/quizzes/${q.id}`, true)));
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
  const renderAvailability = () => {
    const locked = quiz.phase !== "lobby";
    $("edit-bonus").disabled = locked;
    $("content-lock").hidden = !locked;
    $("restart-round").disabled = !quiz.current_round;
    $("reset-quiz").disabled = !quiz.current_round;
    $("shuffle-content").disabled = locked || quiz.content_order.length < 2;
    $("save-stickers").disabled = locked;
    document.querySelectorAll("#add-persons textarea, #add-persons button").forEach((e) => { e.disabled = locked; });
    document.querySelectorAll("#image-list .photo-card").forEach((card, index) => {
      card.draggable = !locked;
      card.querySelectorAll("input,textarea,button").forEach((e) => { e.disabled = locked; });
      card.querySelector("[data-order-up]").disabled = locked || index === 0;
      card.querySelector("[data-order-down]").disabled = locked || index === quiz.content_order.length - 1;
      card.querySelector("[data-drag-handle]").draggable = !locked;
    });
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
    document.querySelectorAll("#add-persons textarea, #add-persons button").forEach((e) => { e.disabled = locked; });
    $("image-list").replaceChildren(...quiz.content_order.map((id, index) => {
      const image = quiz.images.find((p) => p.id === id);
      const person = quiz.persons.find((p) => p.id === (image ? image.person_id : id));
      const card = node("article", undefined, "card photo-card");
      card.draggable = !locked;
      card.dataset.entry = id;
      const fields = node("div", undefined, "field-group");
      const name = node("input", undefined, "content-name");
      name.value = person.name;
      name.maxLength = 80; name.required = true;
      name.dataset.personName = person.id;
      name.setAttribute("aria-label", t("Personenname", "Person name"));
      bindSave(name, "person:" + person.id, async () => {
        quiz = await api(base + `/persons/${person.id}`, "PUT", { name: name.value.trim() });
        document.querySelectorAll(`[data-person-name="${person.id}"]`).forEach((input) => { if (input !== document.activeElement) input.value = name.value.trim(); });
      });
      fields.append(node("h3", `${index + 1}. ${t("Eintrag", "Entry")}`), name);
      if (image) {
        const thumb = node("img");
        thumb.src = base + `/images/${image.id}/thumbnail`;
        thumb.alt = t("Admin-Vorschau (Original)", "Admin preview (original)");
        thumb.loading = "lazy";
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
        fields.append(thumb, node("label", t("Begleittext (automatisch gespeichert)", "Caption (saved automatically)")), text, warning);
      } else {
        fields.append(node("div", t("Noch kein Bild – unten hochladen", "No picture yet – upload below"), "empty-picture"));
      }
      const uploadLabel = node("label", image ? t("Zusätzliches Bild für diese Person", "Additional picture for this person") : t("Bild für diese Person hochladen", "Upload this person's picture"), "upload-label");
      const upload = node("input");
      upload.type = "file"; upload.accept = "image/jpeg,image/png,image/webp";
      upload.addEventListener("change", run(async () => {
        const file = upload.files[0];
        if (!file) return;
        if (file.size > 12 * 1024 * 1024) throw new Error(t("Maximal 12 MiB pro Bild", "Maximum 12 MiB per image"));
        upload.disabled = true;
        try {
          const form = new FormData();
          form.append("file", file); form.append("person_id", person.id); form.append("text", "");
          await mutate(() => api(base + "/images", "POST", form));
        } finally { upload.value = ""; upload.disabled = quiz.phase !== "lobby"; }
      }));
      uploadLabel.append(upload);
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
      if (image) {
        actions.append(button(t("Sticker bearbeiten", "Edit stickers"), () => openEditor(image)),
        button(t("Bild entfernen", "Remove picture"), async () => {
          if (!confirm(t("Bild endgültig löschen?", "Permanently delete picture?"))) return;
          await mutate(() => api(base + `/images/${image.id}`, "DELETE"));
        }, "danger"));
      } else {
        actions.append(button(t("Person löschen", "Delete person"), async () => {
          if (!confirm(t("Person löschen?", "Delete person?"))) return;
          await mutate(() => api(base + `/persons/${person.id}`, "DELETE"));
        }, "danger"));
      }
      card.append(fields, actions);
      card.querySelectorAll("input,textarea,select,button").forEach((e) => { e.disabled = locked; });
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
    renderParticipants();
    renderAvailability();
  };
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
  $("copy-share")?.addEventListener("click", run(async () => {
    await flushSaves();
    if (!navigator.clipboard?.writeText) throw new Error(t("Kopieren nicht unterstützt; den Link im Textfeld manuell kopieren.", "Clipboard unavailable; copy the link from the text field."));
    await navigator.clipboard.writeText($("share-link").value);
    $("settings-status").textContent = t("Teilnahmelink mit geschütztem Einladungscode kopiert.", "Join link with protected invitation code copied.");
  }));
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
