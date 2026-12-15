"use strict";
// Teams tile: one compact card with title, direct link, QR code, quiz ID and PIN.
// The same DOM is the preview and the clipboard HTML. Styles are set through the
// CSSOM, which the strict CSP (style-src 'self') allows; the QR code is shown via a
// blob: URL in the page and embedded as a data: URI only in the copied HTML.
(() => {
  const lang = document.documentElement.lang;
  const t = (de, en) => lang === "en" ? en : de;
  const color = { accent: "#b11f4b", onAccent: "#ffffff", text: "#242424", muted: "#5c5c5c", border: "#dedede", link: "#0078d4" };
  const sans = '"Segoe UI", Arial, Helvetica, sans-serif';
  const mono = 'Consolas, "Courier New", Courier, monospace';
  const width = 380;

  const el = (tag, css, text, attrs = {}) => {
    const e = document.createElement(tag);
    e.style.cssText = css;
    if (text !== undefined) e.textContent = text;
    Object.entries(attrs).forEach(([k, v]) => e.setAttribute(k, v));
    return e;
  };
  const cell = (css, attrs) => el("td", css, undefined, attrs);

  // Whole-number downscale of the QR PNG keeps the modules sharp.
  const qrSize = (natural) => Math.round(natural / Math.ceil(natural / 170));

  const credential = (label, value) => {
    const box = el("div", "margin:0 0 10px 0;");
    box.append(
      el("div", `font:600 12px/16px ${sans};color:${color.muted};text-transform:uppercase;letter-spacing:1px;`, label),
      el("div", `font:700 32px/38px ${mono};color:${color.accent};letter-spacing:4px;`, value));
    return box;
  };

  // data: title, short_id, url, pin (optional); qr: { src, size }
  const build = (data, qr) => {
    const table = el("table", `border-collapse:separate;border-spacing:0;width:${width}px;max-width:100%;background:#ffffff;color:${color.text};border:1px solid ${color.border};border-radius:12px;font-family:${sans};`,
      undefined, { role: "presentation", cellpadding: "0", cellspacing: "0", width: String(width) });
    const body = el("tbody", "");
    table.append(body);
    const row = (...cells) => { const tr = el("tr", ""); tr.append(...cells); body.append(tr); };

    const head = cell(`background:${color.accent};color:${color.onAccent};padding:10px 16px;border-radius:11px 11px 0 0;font:700 15px/20px ${sans};`, { colspan: "2", bgcolor: color.accent });
    head.append(el("span", "font-weight:700;", "quiz"), el("span", "font-weight:400;", " / " + t("Wer ist das?", "Who is it?")));
    row(head);

    const title = cell(`padding:16px 16px 6px 16px;font:700 20px/26px ${sans};color:${color.text};`, { colspan: "2" });
    title.textContent = data.title;
    row(title);

    const creds = cell("padding:8px 8px 4px 16px;vertical-align:top;");
    creds.append(credential(t("Quiz-ID", "Quiz ID"), data.short_id));
    if (data.pin) creds.append(credential("PIN", data.pin));
    const code = cell("padding:8px 16px 4px 8px;vertical-align:top;text-align:right;", { align: "right" });
    code.append(el("img", `display:block;margin:0 0 0 auto;width:${qr.size}px;height:${qr.size}px;border:0;`, undefined,
      { src: qr.src, width: String(qr.size), height: String(qr.size), alt: t("QR-Code zum Direktlink", "QR code for the direct link") }));
    row(creds, code);

    const link = cell(`padding:6px 16px 16px 16px;font:400 14px/20px ${sans};word-break:break-all;`, { colspan: "2" });
    const a = el("a", `color:${color.link};text-decoration:underline;`, data.url, { href: data.url });
    link.append(el("div", `font:400 12px/16px ${sans};color:${color.muted};margin:0 0 2px 0;`, t("Direktlink · oder QR-Code scannen", "Direct link · or scan the QR code")), a);
    row(link);
    return table;
  };

  // The copied markup: the preview with the blob: QR swapped for the embedded PNG. Done on
  // the string, so no element is created that would load the data: URI (img-src forbids it).
  const html = (tile, qr, qrDataURI) => tile.outerHTML.split(`src="${qr.src}"`).join(`src="${qrDataURI}"`);

  const wrap = (ctx, text, max) => {
    const lines = [];
    let line = "";
    for (const word of text.split(/(\s+)/)) {
      if (ctx.measureText(line + word).width <= max) { line += word; continue; }
      if (line.trim()) lines.push(line.trim());
      line = "";
      for (const ch of word.trimStart()) {
        if (ctx.measureText(line + ch).width > max && line) { lines.push(line); line = ""; }
        line += ch;
      }
    }
    if (line.trim()) lines.push(line.trim());
    return lines;
  };

  const roundRect = (ctx, x, y, w, h, r) => {
    ctx.beginPath();
    ctx.moveTo(x + r, y);
    ctx.arcTo(x + w, y, x + w, y + h, r);
    ctx.arcTo(x + w, y + h, x, y + h, r);
    ctx.arcTo(x, y + h, x, y, r);
    ctx.arcTo(x, y, x + w, y, r);
    ctx.closePath();
  };

  // Canvas version of the same card, for chats that take a picture but no rich text.
  const png = (data, qr) => new Promise((resolve, reject) => {
    const scale = 2, pad = 16;
    const probe = document.createElement("canvas").getContext("2d");
    probe.font = `700 20px ${sans}`;
    const titleLines = wrap(probe, data.title, width - 2 * pad);
    probe.font = `400 14px ${sans}`;
    const linkLines = wrap(probe, data.url, width - 2 * pad);
    const rows = data.pin ? 2 : 1;
    const credHeight = rows * 64;
    const bodyHeight = Math.max(credHeight, qr.size);
    const yTitle = 40 + 16, yBody = yTitle + titleLines.length * 26 + 14;
    const yLink = yBody + bodyHeight + 14;
    const height = yLink + 20 + linkLines.length * 20 + pad;
    const canvas = document.createElement("canvas");
    canvas.width = width * scale;
    canvas.height = height * scale;
    const ctx = canvas.getContext("2d");
    ctx.scale(scale, scale);
    ctx.textBaseline = "alphabetic";
    roundRect(ctx, 0.5, 0.5, width - 1, height - 1, 12);
    ctx.fillStyle = "#ffffff";
    ctx.fill();
    ctx.save();
    ctx.clip();
    ctx.fillStyle = color.accent;
    ctx.fillRect(0, 0, width, 40);
    ctx.restore();
    ctx.strokeStyle = color.border;
    ctx.lineWidth = 1;
    roundRect(ctx, 0.5, 0.5, width - 1, height - 1, 12);
    ctx.stroke();
    ctx.fillStyle = color.onAccent;
    ctx.font = `700 15px ${sans}`;
    ctx.fillText("quiz", pad, 26);
    const brandWidth = ctx.measureText("quiz").width;
    ctx.font = `400 15px ${sans}`;
    ctx.fillText(" / " + t("Wer ist das?", "Who is it?"), pad + brandWidth, 26);
    ctx.fillStyle = color.text;
    ctx.font = `700 20px ${sans}`;
    titleLines.forEach((line, i) => ctx.fillText(line, pad, yTitle + 20 + i * 26));
    const credential = (label, value, y) => {
      ctx.fillStyle = color.muted;
      ctx.font = `600 12px ${sans}`;
      ctx.fillText(label.toUpperCase(), pad, y + 12);
      ctx.fillStyle = color.accent;
      ctx.font = `700 32px ${mono}`;
      if ("letterSpacing" in ctx) ctx.letterSpacing = "4px";
      ctx.fillText(value, pad, y + 48);
      if ("letterSpacing" in ctx) ctx.letterSpacing = "0px";
    };
    credential(t("Quiz-ID", "Quiz ID"), data.short_id, yBody);
    if (data.pin) credential("PIN", data.pin, yBody + 64);
    ctx.fillStyle = color.muted;
    ctx.font = `400 12px ${sans}`;
    ctx.fillText(t("Direktlink · oder QR-Code scannen", "Direct link · or scan the QR code"), pad, yLink + 12);
    ctx.fillStyle = color.link;
    ctx.font = `400 14px ${sans}`;
    linkLines.forEach((line, i) => {
      const y = yLink + 34 + i * 20;
      ctx.fillText(line, pad, y);
      ctx.fillRect(pad, y + 2, ctx.measureText(line).width, 1);
    });
    const image = new Image();
    image.onload = () => {
      ctx.imageSmoothingEnabled = false;
      ctx.drawImage(image, width - pad - qr.size, yBody, qr.size, qr.size);
      canvas.toBlob((blob) => blob ? resolve(blob) : reject(new Error("png failed")), "image/png");
    };
    image.onerror = () => reject(new Error("qr failed"));
    image.src = qr.src;
  });

  window.QuizTile = { build, html, png, qrSize };
})();
