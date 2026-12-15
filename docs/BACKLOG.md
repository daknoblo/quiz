# Backlog – quiz

Stand: 2026-12-15 · Status: **Version 1.0.0 veröffentlicht** (Repository und Container-Paket öffentlich, MIT-Lizenz, Doku auf GitHub Pages); offen nur die Punkte unter „Später“

## Ziel

Ein Kahoot-ähnliches **Bilderrätsel fürs Team**. Teammitglieder schicken alte Fotos
(z. B. Kinderfotos) mit optionalem Begleittext. Der Admin lädt sie hoch, deckt
Gesichter bei Bedarf mit Smileys ab und moderiert das Quiz live. Alle Teilnehmer
raten gleichzeitig, wer auf dem Bild ist. Am Ende gibt es eine Rangliste aus
Treffern und Tempo.

Auslieferung als **Docker-Image**, gebaut per GitHub-Actions-Pipeline, gehostet auf
einem eigenen Server hinter Cloudflare.

## Entscheidungen

| # | Thema | Entscheidung |
|---|---|---|
| E1 | Zugang | Link/QR aufrufen → Quiz auswählen → Namen und vierstellige Quiz-PIN eingeben → „Zum Quiz“ → Lobby. Kein Benutzerkonto. |
| E2 | Teilnehmerzahl | Bis 30 gleichzeitig. Namen sind eindeutig; intern zählen IDs. |
| E3 | Wiedereinstieg | Nach Reload/Verbindungsabbruch zurück ins laufende Spiel ohne Punktverlust (Cookie mit Teilnehmer-Token). |
| E4 | Admin | Wechsel oben rechts ins Admin-Menü. Passwort aus Umgebungsvariable. Admin ist gleichzeitig Moderator. |
| E5 | Bilder | Werden **unverändert** gezeigt. Keine automatische Unschärfe. Im Admin-Editor können Smileys/Sticker frei platziert, verschoben, skaliert (und gelöscht) werden, um Gesichter zu verdecken. |
| E6 | Antwortauswahl | Bei jedem Bild stehen **alle Personen** des Quiz zur Wahl, alphabetisch sortiert, mit Suche/Filter. |
| E7 | Personenverwaltung | Eigene Personenliste **je Quiz** (wird mit dem Quiz gelöscht). Pflege in UI und per API. |
| E8 | Zeit | Pro Quiz 1–600 Bonus-Sekunden pro Bild (Standard 60), nur vor Start änderbar. Countdown **nur als Info**; nach Ablauf ohne Bonus weiter tippen, bis zur Admin-Auflösung. Gemessen wird vom Rundenstart bis zum **letzten** Tipp. |
| E8a | Tipp ändern | Bis zur Auflösung beliebig oft änderbar; danach gesperrt. Teilnehmer haben **keinerlei Steuerung** über den Ablauf. |
| E9 | Wertung | Zuerst zählt richtig/falsch, dann Tempo (siehe Wertungsregel). |
| E10 | Begleittext und Auflösung | Begleittext erscheint direkt mit dem Bild. Nach der Auflösung: richtiger Name und Kurzübersicht dieser Runde (kein laufender Gesamtstand). |
| E10a | Zugang zum Quiz | Nur geöffnete Quiz sichtbar. Später Beitretende warten serverseitig bis zur nächsten Bildfreigabe (nächste Runde oder Neustart); verpasste Runden zählen 0. |
| E10b | Bildschirmfreigabe | Owner-Änderung 2026-12-07: separate Präsentationsansicht entfernt; Moderation = normale Quizansicht plus Steuerung, ohne eigene gewertete Tipps und ohne vorzeitige Lösungshinweise. |
| E11 | Live-Anzeige | Teilnehmer sehen, wie viele schon getippt haben. |
| E12 | Geräte | Primär Laptop/Desktop, mobil muss funktionieren (responsive). |
| E13 | Datenschutz | Quiz löschen löscht **alle** zugehörigen Daten: Bilder, Texte, Personen, Teilnehmer, Antworten. |
| E14 | API | Vollständig: alles, was die UI kann (Quiz, Personen, Bilder, Sticker, Steuerung, Löschen). Bearer-Token aus Umgebungsvariable. |
| E15 | Sprache | Deutsch (Standard), Englisch umschaltbar per Flagge. |
| E16 | Betrieb | Nur HTTP im Container; TLS übernimmt Cloudflare. Der erste Zielserver war amd64; seit 1.0.0 gibt es das Image für linux/amd64 und linux/arm64. |
| E17 | Schutz vor Schummeln | Teilnehmer sind IT-affin. Die Lösung darf vor der Auflösung **auf keinem Weg** zum Client gelangen (siehe Epic 6). |
| E18 | Quiz-PIN und Neustarts | Owner-Erweiterung 2026-12-07: verpflichtende vierstellige PIN; autorisierte Links/QR verwenden einen HMAC-geschützten Einladungscode statt einer lesbaren PIN. Anonyme Besucher erhalten keinen Zugangscode. Rundenneustart löscht nur deren Wertung; kompletter Reset löscht alle Antworten/Punkte und behält Teilnehmer in der Lobby. |
| E19 | Beitritt nur mit Quiz-ID und PIN | Owner-Erweiterung 2026-12-14: keine öffentliche Quiz-Liste; kurze zufällige Quiz-ID (`ABC-DEF`) je Quiz; Beitritt immer mit ID + PIN, Direktlink `/q/<ID>` ohne PIN; Einladungscodes entfallen; Teilen-Dialog mit einem Kopieren-Button; Rate-Limits zählen nur Fehlversuche je echter Client-IP (vertrauenswürdiger Proxy), je Quiz zusätzlich ein Gesamtdeckel. |
| E19 | Auflösung und Finale | Eigener Tipp, Richtigkeit, Zeit (auch falsch), Punkte und Ergebnis-Emoji nach Auflösung. Moderator darf erst dann Original und Spielbild umschalten. Im Finale rangweise Freigabe vom letzten bis zum ersten Platz, Gleichstände gemeinsam; verdeckte Ergebnisse bleiben serverseitig verborgen. |
| E20 | Logo | Owner-Erweiterung 2026-12-07: gemeinsames lokales „q/“-SVG als Logo im bestehenden Header und als skalierbares Browser-Tab-Icon. |

### Wertungsregel (bestätigt)

- Richtig: **1000 Punkte** + **Zeitbonus 0–500** (linear, 500 bei 0 s, 0 nach konfigurierter Bonuszeit; Zeit des letzten Tipps).
- Falsch oder kein Tipp: 0 Punkte.
- Rangfolge (Owner-Klarstellung bei Umsetzung): zuerst mehr Treffer, dann mehr
  Gesamtpunkte, dann geringere Gesamtzeit der Treffer.

Damit gewinnt immer, wer mehr richtig hat. Die Trefferzahl wird separat zuerst
verglichen: Die Formel allein garantiert dies über mehrere Runden nicht.
Tempo entscheidet erst bei gleicher Trefferzahl.

## Technik (wie in waim / ai-ui / forecast-tool)

- **Go 1.27.x**, `net/http` (+ ggf. `chi`), serverseitig gerendert mit **templ** (wie waim), wenig JS.
- **SQLite** (`modernc.org/sqlite`, ohne CGO), Bilder als Dateien im Datenverzeichnis.
- **Live-Updates per Server-Sent Events (SSE)** mit Heartbeat alle 15–20 s
  (Cloudflare trennt untätige Verbindungen nach 100 s). Antworten per normalem POST.
- **Sticker-Editor**: Overlays (Emoji, Position, Größe, Drehung optional) werden als
  Daten gespeichert. Der Server rendert daraus das **Spielbild** und liefert
  Teilnehmern **nie das Original** aus (sonst per DevTools aufdeckbar).
- **Image**: Multi-Stage-Build, `gcr.io/distroless/static:nonroot`, linux/amd64 und linux/arm64.
- **Konfiguration** (Präfix `QUIZ_`):
  `QUIZ_ADDR`, `QUIZ_DATA_DIR`, `QUIZ_ADMIN_PASSWORD`, `QUIZ_API_TOKEN`, `QUIZ_BASE_URL` (optional), `TZ`.
  Start verweigern, wenn Passwort/Token fehlen oder zu kurz sind.

## Voraussetzungen und Prüfpunkte vor dem Start

- [x] **ghcr.io-Image**: anfangs privat (Login mit PAT `read:packages`); seit 1.0.0 öffentlich,
      der Pull ist ohne Login möglich.
- [x] **Code-/Secret-Scanning**: im privaten Repo nicht verfügbar (kein GHAS), deshalb Trivy
      als Tabelle im Log mit Abbruch bei kritischen/hohen Funden. Seit dem öffentlichen
      Repository zusätzlich CodeQL, Secret-Scanning mit Push-Protection und Branch-Schutz.
- [x] **Actions-Minuten** für private Repos waren begrenzt: anfangs nur amd64. Veröffentlicht
      wird auf `develop`/`main` sowie bei Versionstags.
- [x] **Server-Architektur**: amd64; das Image läuft zusätzlich auf arm64.
- [x] **Cloudflare**: SSE-Pfad nicht cachen (`Cache-Control: no-store`), Bild-URLs
      `private, no-store`; Upload-Limit 100 MB pro Request (Free-Plan) reicht.
- [x] **Einwilligung** der abgebildeten Personen für die Fotos (Hinweis in README; Bilder nur im
      Quiz-Kontext). Der Hinweis ist umgesetzt; die Einwilligungen holt der Betreiber
      vor dem ersten Einsatz ein, sie können nicht automatisiert bestätigt werden.
- [x] **EXIF entfernen** beim Upload (GPS, Kamera, Datum) und Bilder auf max. ~2000 px verkleinern.

## Backlog

Priorität: **MVP** = erste spielbare Version für das Team-Event (in 1.0.0 umgesetzt); **Später** = danach.

### Epic 0 – Projektgrundlage (MVP)

- [x] **Q-01** Go-Modul, Projektstruktur (`cmd/quiz`, `internal/...`), Makefile, `.gitignore`, LICENSE-Entscheidung.
- [x] **Q-02** Konfiguration aus ENV mit Validierung, strukturierte Logs, `/healthz`.
- [x] **Q-03** SQLite-Schema + Migrationen: Quiz, Person, Bild, Sticker, Teilnehmer, Runde, Antwort.
- [x] **Q-04** Dockerfile (distroless nonroot), `docker-compose.example.yml` mit Volume + Init-Rechten (wie forecast-tool).
- [x] **Q-05** CI: fmt, vet, golangci-lint, Tests (race), govulncheck, Build.
- [x] **Q-06** Release-Workflow auf Tag `v*.*.*`: amd64-Image nach ghcr.io, SBOM, Trivy (ohne SARIF-Upload, Abbruch bei HIGH/CRITICAL), Smoke-Test des Containers.
- [x] **Q-07** Dependabot (gomod, github-actions, docker). Auto-Delete von Branches ist bereits an.
- [x] **Q-08** i18n-Grundlage (de/en), Sprachwahl per Flagge, gespeichert im Cookie.

### Epic 1 – Admin und Verwaltung (MVP)

- [x] **Q-10** Admin-Login per Passwort (Session-Cookie, HttpOnly, SameSite=Strict), Rate-Limit gegen Raten, Logout.
- [x] **Q-11** Quiz anlegen, umbenennen, öffnen/schließen (Sichtbarkeit auf der Startseite), löschen (löscht alle Daten inkl. Dateien, mit Bestätigung).
- [x] **Q-12** Kombinierte Personen-/Bildverwaltung: anlegen, automatische Namens-/Textspeicherung, löschen; Import zeilenweise. Personen ohne Bild stehen in einem eigenen einklappbaren Bereich (nur Antwortoption); die Bildreihenfolge enthält nur Bilder.
- [x] **Q-13** Bilder hochladen (JPEG/PNG/WebP), richtige Person zuordnen, optionaler Begleittext, Reihenfolge per Drag & Drop.
- [x] **Q-14** Upload-Verarbeitung: Typprüfung, Größenlimit, EXIF entfernen, verkleinern, Vorschaubild.

### Epic 2 – Sticker-Editor (MVP)

- [x] **Q-20** Editor im Admin: 20 deckende Gesichter und neutrale Abdeckungen aus gemeinsamer Server-/Vorschau-Palette; auf Bild ziehen, verschieben, skalieren, löschen (Maus + Touch).
- [x] **Q-21** Overlays speichern (relative Koordinaten 0–1, damit unabhängig von der Anzeigegröße).
- [x] **Q-22** Serverseitiges Rendern des Spielbilds (Original + Sticker) und Cache-Invalidierung bei Änderung.
- [x] **Q-23** Teilnehmer erhalten nur das gerenderte Bild; Original nur für Admin.

### Epic 3 – Spielablauf (MVP)

- [x] **Q-30** Automatisch aktualisierte Startseite mit geöffneten Quiz (alle fünf Sekunden, ohne Seitenreload) → Namen/PIN eingeben → „Zum Quiz“ → synchronisierte Lobby bis zur Moderator-Freigabe. Später Beitretende warten bis zur nächsten Freigabe. QR-Codes auf den Übersichten vergrößerbar, als PNG kopierbar/speicherbar; PIN nur für autorisierte Einladungen.
- [x] **Q-31** Teilnehmer-Token im Cookie; Wiedereinstieg nach Reload in den aktuellen Zustand.
- [x] **Q-32** Moderationsansicht: Start, Zurück, Auflösen, Nächstes Bild (überspringt eine offene Runde), Stopp; Anzeige „x von y haben getippt“.
- [x] **Q-33** Rundenansicht Teilnehmer: Bild + Begleittext als Sprechblasen-Zitat, Namensliste mit Suche und hervorgehobenem eigenen Tipp, Tipp bis zur Auflösung änderbar, runder Countdown mit konfigurierter Bonuszeit, Tipp-Zähler zwischen Titel und Uhr über dem Bild, grüner/roter Sync-Status. Keine Steuerelemente für den Ablauf.
- [x] **Q-34** Live-Synchronisation per SSE: Zustandswechsel, Tipp-Zähler, Countdown-Start (Serverzeit), Heartbeat.
- [x] **Q-35** Antwortzeit serverseitig messen (Rundenstart → Eingang des letzten Tipps), nicht vom Client. Tipps nach Auflösung werden abgewiesen.
- [x] **Q-36** Auflösung: Bild, richtiger Name, Begleittext, eigener Tipp mit richtig/falsch/kein Tipp, Reaktionszeit, Basis-/Bonuspunkte und Emoji. Kurzübersicht der Runde statt Zwischenstand (Q-90); die Gesamt-Rangliste erscheint erst in der Siegerehrung.
- [x] **Q-37** Endauswertung: Podest für die ersten drei Ränge, Restliste und Detailtabelle. Moderator deckt die Ränge von hinten auf, Gleichstände gemeinsam. Keine Übertragung noch verdeckter Platzierungen; Zeit- und Punkteverteilung je Spieler und Bild, auch für falsche Tipps.

### Epic 4 – API (MVP)

- [x] **Q-40** REST-API `/api/v1` mit `Authorization: Bearer <QUIZ_API_TOKEN>`, JSON, Token-Vergleich in konstanter Zeit.
- [x] **Q-41** Endpunkte: Quiz (CRUD), Personen (CRUD, Bulk), Bilder (Upload multipart, Metadaten, Reihenfolge, Löschen), Sticker (CRUD), Spielsteuerung (start/next/advance/back/reveal/skip/stop), Ergebnisse (lesen).
- [x] **Q-42** OpenAPI-Beschreibung im Repo + Beispiele mit `curl`.
- [x] **Q-43** Kleines CLI (`cmd/quizctl`): Ordner mit Bildern + `quiz.yaml` (Datei → Person, Text) in einem Schritt hochladen.

- [x] **Q-38** Auf Owner-Wunsch (2026-12-07) in die Moderation integriert statt separater Präsentationsansicht: Bild, Begleittext, Countdown, Tipp-Zähler, nach Auflösung Name + Kurzübersicht der Runde, am Ende Siegerehrung. Zeigt **nie** die Lösung vor der Auflösung.
- [x] **Q-39** Moderationsansicht so gestalten, dass sie gefahrlos geteilt werden kann: Lösung standardmäßig verborgen, nur per bewusstem Klick kurz einblendbar (oder Moderation in eigenem Fenster).
      Original-Umschalter und zugehöriger Bildabruf erst nach Auflösung; kein
      Verwaltungslink im Moderations-Steuerbereich.

### Epic 5 – Qualität und Betrieb (MVP)

- [x] **Q-50** Tests: Wertung, Zustandsautomat der Runde, API-Auth, Löschen (keine Restdaten).
- [x] **Q-51** Lasttest: 30 gleichzeitige SSE-Clients + Tipps im selben Sekundenfenster.
- [x] **Q-52** Sicherheits-Header (CSP, keine externen Schriften/CDNs), CSRF-Schutz für Admin-Formulare.
- [x] **Q-53** README: Betrieb auf VPS, ENV-Variablen, ghcr-Login, Cloudflare-Hinweise, Datenschutz-Hinweis.

### Epic 6 – Schutz vor Schummeln (MVP)

Annahme: Teilnehmer nutzen DevTools, lesen Netzwerkverkehr mit, raten URLs und
schreiben eigene Requests. Die Lösung ist erst nach der Auflösung öffentlich.

**Lösung verlässt den Server nicht zu früh**
- [x] **Q-70** Runden-Daten an Teilnehmer enthalten **keine** Lösung: keine Person-ID, kein Name, kein Hinweis im HTML, in SSE-Events, Attributen, Kommentaren oder JS-Variablen. Die Lösung wird erst mit dem Auflösungs-Event gesendet.
- [x] **Q-71** Antwort auf einen Tipp sagt **nicht**, ob er richtig ist (sonst könnte man durch Ändern alle Namen durchprobieren). Nur „gespeichert“.
- [x] **Q-72** „x von y haben getippt“ zeigt nur die Anzahl, **keine Verteilung** auf Namen vor der Auflösung.
- [x] **Q-73** Namensliste immer alphabetisch und für alle Runden identisch (keine Reihenfolge-Hinweise).

**Bilder geben nichts preis**
- [x] **Q-74** Spielbild wird serverseitig **neu kodiert**: Sticker fest eingerechnet und deckend (kein Alpha), keine Ebenen, **alle Metadaten entfernt** (EXIF, XMP, ICC-Kommentare, **eingebettete EXIF-Vorschaubilder** – die enthalten sonst das unbearbeitete Original).
- [x] **Q-75** Originalbilder liegen außerhalb der ausgelieferten Pfade und sind nur mit Admin-Session abrufbar.
- [x] **Q-76** Bild-URLs sind zufällig und kurzlebig (z. B. signiertes Token pro Runde), **keine** fortlaufenden IDs, keine Original-Dateinamen, kein Inhalts-Hash. Ein Bild ist nur abrufbar, solange seine Runde läuft oder aufgelöst ist – **kein Vorabruf künftiger Bilder** durch URL-Raten.
- [x] **Q-77** Hochgeladene Dateinamen werden verworfen (sie heißen oft wie die Person).
- [x] **Q-78** Warnung im Admin, wenn der Begleittext den Namen (oder Vornamen) der Lösung enthält.

**Spielablauf ist manipulationssicher**
- [x] **Q-79** Zustandsautomat nur auf dem Server; Teilnehmer-Endpunkte können nur beitreten und tippen. Steuer-Endpunkte nur mit Admin-Session oder API-Token.
- [x] **Q-80** Teilnehmer-Token: zufällig (≥128 Bit), HttpOnly, Secure (hinter Cloudflare), SameSite=Lax; an genau einen Namen gebunden. Ein vergebener Name kann nicht von einem anderen Browser übernommen werden (Admin kann Teilnehmer zurücksetzen/entfernen).
- [x] **Q-81** Tipps nur für die eigene ID, nur für die aktuelle Runde, nur vor Auflösung; Zeit ausschließlich serverseitig. Client-Zeitstempel werden ignoriert.
- [x] **Q-82** Rate-Limits: Beitritt, Tipps, Admin-Login (mit Sperre nach Fehlversuchen). Max. Teilnehmer je Quiz begrenzt; Namen auf Länge/Zeichen geprüft.
- [x] **Q-83** Eingaben überall escapen (templ), strikte CSP ohne Inline-Skripte, keine externen Ressourcen, CSRF-Schutz für alle zustandsändernden Admin-Requests.

**Nachweis**
- [x] **Q-84** Automatisierter Test „kein Leak“: spielt eine Runde durch und durchsucht **alle** Antworten an Teilnehmer (HTML, JSON, SSE, Bild-Bytes/Metadaten) vor der Auflösung nach Name und ID der Lösung.
- [x] **Q-85** Test: künftige Bild-URLs und Original-URLs liefern 403/404; Tipp-Antwort ist für richtig und falsch byte-gleich.

Nachweispräzisierung zu Q-70/Q-84: E6 verlangt ausdrücklich die vollständige
öffentliche Auswahlliste aller Namen. Der Leak-Test erlaubt ausschließlich diese
unmarkierte, in allen Runden identische Liste; ihre Auswahl-Keys sind von internen
Person-IDs unabhängig. Außerhalb dieser Liste dürfen Lösungsname und interne
Lösungs-ID vor der Auflösung nirgends erscheinen, auch nicht im HTML, SSE oder
in Bild-Metadaten. Die interne Lösungs-ID ist auch in der rohen Optionsliste verboten.

### Epic 7 – Moderationsablauf, Abschlussbericht und Release (Wunsch vom 2026-12-15)

Entscheidungen: **E21** Steuerung dreigeteilt (links Start; mittig Zurück · Auflösen · Original anzeigen · Nächstes Bild; rechts destruktiv in Rot); „Überspringen“ entfällt als eigener Button. **E22** Zurück ist eine reine Rückblick-Ansicht der vorherigen, aufgelösten Runde (keine Abstimmung, Punkte unverändert), nur zwischen den Runden. **E23** Nach der Auflösung nur eine Kurzübersicht der Runde (Top 5 richtige Tipps nach Zeit, „x von y richtig“); Gesamt-Rangliste erst in der Siegerehrung. **E24** Abschlussbericht nur für Admin/API, mit Originalbildern, `no-store` und Vertraulichkeitshinweis. **E26** Lizenz MIT und öffentliches Repository/Paket ab 1.0.0; Releases über Tag `vX.Y.Z` auf `main` (siehe [releasing.md](releasing.md)). **E25** Der Bericht wird als PDF serverseitig in Go erzeugt (`GET …/report.pdf`, eigene Fußzeile „Seite x von y“, Bilder als JPEG ≤ 1600 px/400 dpi, unter 10 MB), weil Browser-Druck Kopf-/Fußzeilen ergänzt und je nach Plattform PDFs stark aufbläht; HTML bleibt als Vorschau.

- [x] **Q-90** Kurzübersicht je Runde statt Zwischenstand: Top 5 richtige Tipps nach Antwortzeit (Name, Zeit mit einer Nachkommastelle, Rundenpunkte), „x von y richtig“, Gleichstände teilen den Platz; Teilnehmer zusätzlich mit eigenem Rundenergebnis, ohne Gesamtplatz.
- [x] **Q-91** Neue Moderations-Steuerung: einzeilig, links Start, mittig Zurück/Auflösen/Original anzeigen/Nächstes Bild, rechts destruktive Aktionen; „Nächstes Bild“ überspringt eine offene Runde (mit Rückfrage) bzw. startet die nächste.
- [x] **Q-92** Zurück/Vor: Server-State `view_round` neben `current_round`, SSE und Teilnehmer folgen; keine Tipps im Rückblick, keine Lösung bei übersprungenen oder künftigen Runden; API `control/back`, `control/advance`.
- [x] **Q-93** Abschlussbericht `GET …/report` (Deckblatt, eine Seite je Bild mit Original ohne Sticker und allen Tipps, Podest und Rangliste), HTML-Vorschau mit eingebetteten Bildern.
- [x] **Q-94** Abschlussbericht als serverseitig erzeugtes PDF `GET …/report.pdf` (eigene Fußzeile „Seite x von y“ mittig, keine Browser-Kopf-/Fußzeilen, Tabellenumbruch mit wiederholtem Kopf, Bilder als JPEG mit Größenbudget, 18 Fotos unter 10 MB); Button „PDF herunterladen“ in der Siegerehrung.
- [x] **Q-95** Verwaltung: Teilen-Button in der Aktionszeile, Übersichtskachel mit Gesamtstatistik (`GET /stats`: Quizze, Bilder, Speicher, Version).
- [x] **Q-96** Release 1.0.0: stable-Kanal (`main` = `latest`, Tag `vX.Y.Z`), Multi-Arch amd64/arm64, Versionsinfo im Binary, GitHub Release; Doku unter `docs/` und als Pages-Seite.
- [x] **Q-97** Repository öffentlich: CodeQL, SECURITY.md, Aufräumen alter `sha-`-Images, Secret-Scanning, Branch-Schutz für `main`/`develop`; Datenschutz-Durchsicht von Baum und Historie ohne Funde.
- [x] **Q-98** Lizenz MIT (`LICENSE`, `THIRD_PARTY_NOTICES.md` für die eingebetteten Go-Schriften, beides auch unter `/licenses` im Image); Container-Paket öffentlich.

### Später

- [ ] **Q-61** Ergebnisse als CSV/JSON exportieren.
- [ ] **Q-62** Quiz duplizieren / Personenliste aus anderem Quiz übernehmen.
- [ ] **Q-63** Weitere Sticker (eigene PNGs hochladen, Unschärfe-Pinsel als Alternative zum Smiley).
- [ ] **Q-64** Automatisches Löschen eines Quiz nach X Tagen (optional).
- [ ] **Q-65** Sounds/Animationen bei Auflösung und Siegerehrung.

## Offene Fragen

Keine. Alle Fragen sind beantwortet und oben eingearbeitet.
