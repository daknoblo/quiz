"use strict";
(() => {
  const { t, $, node, error, clearError, run, request, button, link } = window.QuizUI;
  const qid = document.body.dataset.quiz;
  const base = `/admin/api/quizzes/${qid}`;
  let csrf, quiz, dragging, editor;
  const api = (path, method = "GET", data) => request(path, {
    method, headers: { "X-CSRF-Token": csrf },
    body: data === undefined ? undefined : (data instanceof FormData ? data : JSON.stringify(data))
  });
  const personSelect = (selected) => {
    const select = node("select");
    quiz.persons.slice().sort((a, b) => a.name.localeCompare(b.name, "de")).forEach((person) => {
      const option = node("option", person.name);
      option.value = person.id;
      option.selected = person.id === selected;
      select.append(option);
    });
    return select;
  };
  const refresh = async () => {
    if (!qid) {
      const quizzes = await api("/admin/api/quizzes");
      $("admin-list").replaceChildren(...quizzes.map((q) => {
        const card = node("article", undefined, "card");
        card.append(node("h2", q.title), node("p", q.open ? t("Geöffnet", "Open") : t("Geschlossen", "Closed"), "muted"),
          link(t("Verwalten →", "Manage →"), `/admin/quizzes/${q.id}`, "button"));
        return card;
      }));
      return;
    }
    quiz = await api(base);
    render();
  };
  const reorder = async (ids) => { await api(base + "/images/order", "PUT", { ids }); await refresh(); };
  const nameWarning = (text, person) => person?.name.toLocaleLowerCase().split(/\s+/).some((part) => part.length >= 2 && text.toLocaleLowerCase().includes(part));
  const render = () => {
    const locked = quiz.phase !== "lobby";
    $("edit-title").value = quiz.title;
    $("quiz-open").checked = quiz.open;
    $("content-lock").hidden = !locked;
    $("person-list").replaceChildren(...quiz.persons.map((person) => {
      const row = node("div", undefined, "row person-row");
      const input = node("input");
      input.value = person.name;
      input.maxLength = 80;
      input.setAttribute("aria-label", t("Personenname", "Person name"));
      row.append(input, button(t("Umbenennen", "Rename"), async () => {
        await api(base + `/persons/${person.id}`, "PUT", { name: input.value.trim() }); await refresh();
      }), button(t("Löschen", "Delete"), async () => {
        if (!confirm(t("Person löschen?", "Delete person?"))) return;
        await api(base + `/persons/${person.id}`, "DELETE"); await refresh();
      }, "danger"));
      row.querySelectorAll("input,button").forEach((e) => { e.disabled = locked; });
      return row;
    }));
    const select = personSelect($("upload-person").value);
    $("upload-person").replaceChildren(...select.children);
    document.querySelectorAll("#add-persons input, #add-persons textarea, #add-persons button, #upload-image input, #upload-image textarea, #upload-image select, #upload-image button").forEach((e) => { e.disabled = locked; });
    $("image-list").replaceChildren(...quiz.images.map((image, index) => {
      const card = node("article", undefined, "card photo-card");
      card.draggable = !locked;
      card.dataset.image = image.id;
      const thumb = node("img");
      thumb.src = base + `/images/${image.id}/thumbnail`;
      thumb.alt = t("Admin-Vorschau (Original)", "Admin preview (original)");
      thumb.loading = "lazy";
      const form = node("form");
      const person = personSelect(image.person_id);
      person.setAttribute("aria-label", t("Richtige Person", "Correct person"));
      const text = node("textarea");
      text.value = image.text;
      text.maxLength = 2000;
      text.setAttribute("aria-label", t("Begleittext", "Companion text"));
      const warning = node("p", t("Achtung: Text enthält die Lösung!", "Warning: text contains the solution!"), "warning");
      const warn = () => { warning.hidden = !nameWarning(text.value, quiz.persons.find((p) => p.id === person.value)); };
      text.addEventListener("input", warn); person.addEventListener("change", warn); warn();
      const save = node("button", t("Metadaten speichern", "Save metadata"));
      form.append(node("h3", `${index + 1}. ${t("Bild", "Picture")}`), thumb, person, text, warning, save);
      form.addEventListener("submit", run(async () => {
        await api(base + `/images/${image.id}`, "PUT", { person_id: person.value, text: text.value }); await refresh();
      }));
      const actions = node("div", undefined, "row");
      const up = button("↑", async () => {
        const ids = quiz.images.map((v) => v.id);
        [ids[index - 1], ids[index]] = [ids[index], ids[index - 1]];
        await reorder(ids);
      });
      up.setAttribute("aria-label", t("Nach oben", "Move up"));
      const down = button("↓", async () => {
        const ids = quiz.images.map((v) => v.id);
        [ids[index + 1], ids[index]] = [ids[index], ids[index + 1]];
        await reorder(ids);
      });
      down.setAttribute("aria-label", t("Nach unten", "Move down"));
      actions.append(button(t("Sticker bearbeiten", "Edit stickers"), () => openEditor(image)), up, down,
        button(t("Bild löschen", "Delete picture"), async () => {
          if (!confirm(t("Bild endgültig löschen?", "Permanently delete picture?"))) return;
          await api(base + `/images/${image.id}`, "DELETE"); await refresh();
        }, "danger"));
      card.append(form, actions);
      card.querySelectorAll("input,textarea,select,button").forEach((e) => { e.disabled = locked; });
      up.disabled = locked || index === 0;
      down.disabled = locked || index === quiz.images.length - 1;
      card.addEventListener("dragstart", (event) => {
        if (locked || event.target !== card) { event.preventDefault(); return; }
        dragging = image.id;
        event.dataTransfer.effectAllowed = "move";
        event.dataTransfer.setData("text/plain", image.id);
      });
      card.addEventListener("dragover", (event) => { if (!locked && dragging) event.preventDefault(); });
      card.addEventListener("drop", run(async (event) => {
        if (locked || !dragging || dragging === image.id) return;
        const ids = quiz.images.map((v) => v.id).filter((id) => id !== dragging);
        ids.splice(ids.indexOf(image.id), 0, dragging);
        dragging = undefined;
        await reorder(ids);
      }));
      card.addEventListener("dragend", () => { dragging = undefined; });
      return card;
    }));
    $("participant-list").replaceChildren(...quiz.participants.map((p) => {
      const row = node("div", undefined, "row spread participant-row");
      row.append(node("span", p.name), button(t("Entfernen und Namen freigeben", "Remove and release name"), async () => {
        if (!confirm(t("Alle Antworten und Punkte dieser Person löschen?", "Delete all answers and points for this participant?"))) return;
        await api(base + `/participants/${p.id}`, "DELETE"); await refresh();
      }, "danger"));
      return row;
    }));
  };
  $("login-form").addEventListener("submit", run(async () => {
    const result = await request("/admin/login", { method: "POST", headers: { "X-CSRF-Token": csrf }, body: JSON.stringify({ password: $("password").value }) });
    $("password").value = "";
    csrf = result.csrf;
    $("login-panel").hidden = true;
    $("admin-shell").hidden = false;
    await refresh();
  }));
  $("logout").addEventListener("click", run(async () => { await api("/admin/logout", "POST"); location.assign("/admin"); }));
  $("create-quiz")?.addEventListener("submit", run(async () => {
    const q = await api("/admin/api/quizzes", "POST", { title: $("quiz-title").value.trim() });
    location.assign(`/admin/quizzes/${q.id}`);
  }));
  $("quiz-settings")?.addEventListener("submit", run(async () => {
    await api(base, "PUT", { title: $("edit-title").value.trim(), open: $("quiz-open").checked }); await refresh();
  }));
  $("delete-quiz")?.addEventListener("click", run(async () => {
    if (!confirm(t("Wirklich das Quiz mit ALLEN Bildern, Personen, Teilnehmern und Antworten löschen?", "Really delete this quiz and ALL pictures, people, participants and answers?"))) return;
    await api(base + `?confirm=${qid}`, "DELETE"); location.assign("/admin");
  }));
  $("add-persons")?.addEventListener("submit", run(async () => {
    await api(base + "/persons/bulk", "POST", { names: $("person-names").value.split(/\r?\n/).map((v) => v.trim()).filter(Boolean) });
    $("person-names").value = ""; await refresh();
  }));
  $("upload-image")?.addEventListener("submit", run(async (event) => {
    const submit = event.submitter;
    submit.disabled = true;
    try { await api(base + "/images", "POST", new FormData($("upload-image"))); $("upload-image").reset(); await refresh(); }
    finally { submit.disabled = quiz.phase !== "lobby"; }
  }));
  ["upload-text", "upload-person"].forEach((id) => $(id)?.addEventListener("input", () => {
    $("text-warning").hidden = !nameWarning($("upload-text").value, quiz?.persons.find((p) => p.id === $("upload-person").value));
  }));
  const canvas = $("editor-canvas");
  const drawEditor = () => {
    if (!editor) return;
    const ctx = canvas.getContext("2d");
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    ctx.drawImage(editor.img, 0, 0);
    for (const [index, sticker] of editor.stickers.entries()) {
      const radius = sticker.size * Math.min(canvas.width, canvas.height) / 2;
      const cx = sticker.x * canvas.width, cy = sticker.y * canvas.height;
      // These colors are the raster image content, not UI theme colors.
      ctx.fillStyle = "rgb(255 205 40)";
      ctx.beginPath(); ctx.arc(cx, cy, radius, 0, 2 * Math.PI); ctx.fill();
      ctx.fillStyle = "rgb(32 28 20)";
      if (sticker.kind === "cool") ctx.fillRect(cx - .78 * radius, cy - .4 * radius, 1.56 * radius, .38 * radius);
      else [-.34, .34].forEach((x) => ctx.fillRect(cx + (x - .12) * radius, cy - .38 * radius, .24 * radius, .28 * radius));
      ctx.strokeStyle = ctx.fillStyle; ctx.lineWidth = .12 * radius; ctx.beginPath();
      for (let x = -.5; x <= .5; x += .02) {
        const y = sticker.kind === "neutral" ? .4 : .48 - .5 * x * x;
        if (x === -.5) ctx.moveTo(cx + x * radius, cy + y * radius); else ctx.lineTo(cx + x * radius, cy + y * radius);
      }
      ctx.stroke();
      if (index === editor.selected) {
        ctx.strokeStyle = getComputedStyle(document.documentElement).getPropertyValue("--cp-accent");
        ctx.lineWidth = Math.max(2, canvas.width / 400);
        ctx.strokeRect(cx - radius, cy - radius, radius * 2, radius * 2);
      }
    }
    const selected = editor.stickers[editor.selected];
    $("sticker-size").disabled = !selected;
    $("remove-sticker").disabled = !selected;
    if (selected) $("sticker-size").value = selected.size;
  };
  const openEditor = async (image) => {
    const img = new Image();
    img.src = base + `/images/${image.id}/original`;
    await img.decode();
    editor = { image, img, stickers: image.stickers.map((s) => ({ ...s })), selected: -1 };
    canvas.width = img.naturalWidth;
    canvas.height = img.naturalHeight;
    drawEditor();
    $("sticker-dialog").showModal();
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
  const position = (event) => {
    const box = canvas.getBoundingClientRect();
    return { x: Math.max(0, Math.min(1, (event.clientX - box.left) / box.width)), y: Math.max(0, Math.min(1, (event.clientY - box.top) / box.height)) };
  };
  canvas?.addEventListener("dragover", (event) => event.preventDefault());
  canvas?.addEventListener("drop", (event) => {
    event.preventDefault();
    const kind = event.dataTransfer.getData("application/quiz-sticker");
    if (["smile", "cool", "neutral"].includes(kind)) { const p = position(event); addSticker(kind, p.x, p.y); }
  });
  canvas?.addEventListener("pointerdown", (event) => {
    const p = position(event);
    editor.selected = -1;
    for (let i = editor.stickers.length - 1; i >= 0; i--) {
      const s = editor.stickers[i];
      const radius = s.size * Math.min(canvas.width, canvas.height) / 2;
      if (Math.hypot((p.x - s.x) * canvas.width, (p.y - s.y) * canvas.height) <= radius) { editor.selected = i; break; }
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
    await api(base + `/images/${editor.image.id}/stickers`, "PUT", { stickers: editor.stickers });
    $("sticker-dialog").close(); await refresh();
  }));
  run(async () => {
    const info = await request("/admin/session");
    csrf = info.csrf;
    $("login-panel").hidden = info.authenticated;
    $("admin-shell").hidden = !info.authenticated;
    if (info.authenticated) await refresh();
  })();
})();
