# Backlog – quiz

Stand: 2026-12-04 · Status: Entwurf, mit Owner abgestimmt (Runde 1)

## Ziel

Ein Kahoot-ähnliches **Bilderrätsel fürs Team**. Kolleg:innen schicken alte Fotos
(z. B. Kinderfotos) mit optionalem Begleittext. Der Admin lädt sie hoch, deckt
Gesichter bei Bedarf mit Smileys ab und moderiert das Quiz live. Alle Teilnehmenden
raten gleichzeitig, wer auf dem Bild ist. Am Ende gibt es eine Rangliste aus
Treffern und Tempo.

Auslieferung als **Docker-Image**, gebaut per GitHub-Actions-Pipeline, gehostet auf
dem eigenen VPS hinter Cloudflare.

## Entscheidungen

| # | Thema | Entscheidung |
|---|---|---|
| E1 | Zugang | Link aufrufen → Quiz auswählen → Namen eingeben. Kein Login, keine Registrierung. |
| E2 | Teilnehmerzahl | Bis 30 gleichzeitig. Namen sind eindeutig; intern zählen IDs. |
| E3 | Wiedereinstieg | Nach Reload/Verbindungsabbruch zurück ins laufende Spiel ohne Punktverlust (Cookie mit Teilnehmer-Token). |
| E4 | Admin | Wechsel oben rechts ins Admin-Menü. Passwort aus Umgebungsvariable. Admin ist gleichzeitig Moderator. |
| E5 | Bilder | Werden **unverändert** gezeigt. Keine automatische Unschärfe. Im Admin-Editor können Smileys/Sticker frei platziert, verschoben, skaliert (und gelöscht) werden, um Gesichter zu verdecken. |
| E6 | Antwortauswahl | Bei jedem Bild stehen **alle Personen** des Quiz zur Wahl (Suche/Filter in der Liste, weil bis ~30+ Namen). |
| E7 | Personenverwaltung | Admin pflegt die Personenliste (anlegen, umbenennen, löschen) in der UI und per API. |
| E8 | Zeit | Countdown 60 s oben rechts **nur als Info**. Runde beenden/Auflösung steuert der Admin. Gemessen wird die Zeit vom Rundenstart bis zum Tipp. |
| E9 | Wertung | Zuerst zählt richtig/falsch, dann Tempo (siehe Wertungsregel). |
| E10 | Nach jedem Bild | Auflösung: Originalbild (mit Stickern), Name, Begleittext, Zwischenstand. |
| E11 | Live-Anzeige | Teilnehmende sehen, wie viele schon getippt haben. |
| E12 | Geräte | Primär Laptop/Desktop, mobil muss funktionieren (responsive). |
| E13 | Datenschutz | Quiz löschen löscht **alle** zugehörigen Daten: Bilder, Texte, Personen, Teilnehmer, Antworten. |
| E14 | API | Vollständig: alles, was die UI kann (Quiz, Personen, Bilder, Sticker, Steuerung, Löschen). Bearer-Token aus Umgebungsvariable. |
| E15 | Sprache | Deutsch (Standard), Englisch umschaltbar per Flagge. |
| E16 | Betrieb | Nur HTTP im Container; TLS übernimmt Cloudflare. |

### Wertungsregel (Vorschlag, bitte bestätigen)

- Richtig: **1000 Punkte** + **Zeitbonus 0–500** (linear, 500 bei 0 s, 0 ab 60 s).
- Falsch oder kein Tipp: 0 Punkte.
- Rangfolge: Punkte; bei Gleichstand mehr Treffer, dann geringere Gesamtzeit der Treffer.

Damit gewinnt immer, wer mehr richtig hat (ein Treffer mehr ist mehr wert als jeder
Zeitbonus), Tempo entscheidet erst unter Gleichen.

## Technik (wie in enhancer / waim / ai-ui / forecast-tool)

- **Go 1.27.x**, `net/http` (+ ggf. `chi`), serverseitig gerendert mit **templ** (wie waim), wenig JS.
- **SQLite** (`modernc.org/sqlite`, ohne CGO), Bilder als Dateien im Datenverzeichnis.
- **Live-Updates per Server-Sent Events (SSE)** mit Heartbeat alle 15–20 s
  (Cloudflare trennt untätige Verbindungen nach 100 s). Antworten per normalem POST.
- **Sticker-Editor**: Overlays (Emoji, Position, Größe, Drehung optional) werden als
  Daten gespeichert. Der Server rendert daraus das **Spielbild** und liefert
  Teilnehmenden **nie das Original** aus (sonst per DevTools aufdeckbar).
- **Image**: Multi-Stage-Build, `gcr.io/distroless/static:nonroot`, amd64 + arm64.
- **Konfiguration** (Präfix `QUIZ_`):
  `QUIZ_ADDR`, `QUIZ_DATA_DIR`, `QUIZ_ADMIN_PASSWORD`, `QUIZ_API_TOKEN`, `QUIZ_BASE_URL` (optional), `TZ`.
  Start verweigern, wenn Passwort/Token fehlen oder zu kurz sind.

## Voraussetzungen und Prüfpunkte vor dem Start

- [ ] **ghcr.io-Image ist privat** (privates Repo). Der VPS braucht `docker login ghcr.io`
      mit einem PAT (nur `read:packages`). Alternativ Paket später öffentlich stellen.
- [ ] **Kein Code-/Secret-Scanning im privaten Repo** (kein GHAS): kein CodeQL-Workflow,
      Trivy-Ergebnis nicht als SARIF hochladen, sondern als Tabelle im Log und
      Build bei kritischen/hohen Funden abbrechen. Kein Branch-Schutz verfügbar.
- [ ] **Actions-Minuten** für private Repos begrenzt (2000/Monat frei): arm64 nativ
      (`ubuntu-24.04-arm`) statt QEMU bauen, Release nur auf Tag.
- [ ] **VPS-Architektur** (amd64 oder arm64?) – bestimmt, ob arm64 überhaupt nötig ist.
- [ ] **Cloudflare**: SSE-Pfad nicht cachen (`Cache-Control: no-store`), Bild-URLs
      `private, no-store`; Upload-Limit 100 MB pro Request (Free-Plan) reicht.
- [ ] **Einwilligung** der Kolleg:innen für die Fotos (Hinweis in README; Bilder nur im Quiz-Kontext).
- [ ] **EXIF entfernen** beim Upload (GPS, Kamera, Datum) und Bilder auf max. ~2000 px verkleinern.

## Backlog

Priorität: **MVP** = erste spielbare Version für das Team-Event; **Später** = danach.

### Epic 0 – Projektgrundlage (MVP)

- [ ] **Q-01** Go-Modul, Projektstruktur (`cmd/quiz`, `internal/...`), Makefile, `.gitignore`, LICENSE-Entscheidung.
- [ ] **Q-02** Konfiguration aus ENV mit Validierung, strukturierte Logs, `/healthz`.
- [ ] **Q-03** SQLite-Schema + Migrationen: Quiz, Person, Bild, Sticker, Teilnehmer, Runde, Antwort.
- [ ] **Q-04** Dockerfile (distroless nonroot), `docker-compose.example.yml` mit Volume + Init-Rechten (wie forecast-tool).
- [ ] **Q-05** CI: fmt, vet, golangci-lint, Tests (race), govulncheck, Build.
- [ ] **Q-06** Release-Workflow auf Tag `v*.*.*`: Multi-Arch-Image nach ghcr.io, SBOM, Trivy (ohne SARIF-Upload), Smoke-Test des Containers.
- [ ] **Q-07** Dependabot (gomod, github-actions, docker). Auto-Delete von Branches ist bereits an.
- [ ] **Q-08** i18n-Grundlage (de/en), Sprachwahl per Flagge, gespeichert im Cookie.

### Epic 1 – Admin und Verwaltung (MVP)

- [ ] **Q-10** Admin-Login per Passwort (Session-Cookie, HttpOnly, SameSite=Strict), Rate-Limit gegen Raten, Logout.
- [ ] **Q-11** Quiz anlegen, umbenennen, löschen (löscht alle Daten inkl. Dateien, mit Bestätigung).
- [ ] **Q-12** Personenverwaltung: anlegen, umbenennen, löschen; Import als Liste (eine Person pro Zeile).
- [ ] **Q-13** Bilder hochladen (JPEG/PNG/WebP), richtige Person zuordnen, optionaler Begleittext, Reihenfolge per Drag & Drop.
- [ ] **Q-14** Upload-Verarbeitung: Typprüfung, Größenlimit, EXIF entfernen, verkleinern, Vorschaubild.

### Epic 2 – Sticker-Editor (MVP)

- [ ] **Q-20** Editor im Admin: Emoji/Smiley aus Palette auf Bild ziehen, verschieben, skalieren, löschen (Maus + Touch).
- [ ] **Q-21** Overlays speichern (relative Koordinaten 0–1, damit unabhängig von der Anzeigegröße).
- [ ] **Q-22** Serverseitiges Rendern des Spielbilds (Original + Sticker) und Cache-Invalidierung bei Änderung.
- [ ] **Q-23** Teilnehmende erhalten nur das gerenderte Bild; Original nur für Admin.

### Epic 3 – Spielablauf (MVP)

- [ ] **Q-30** Startseite: Liste der Quiz → Namen eingeben → Lobby („Warte auf Start“, Liste der Mitspielenden).
- [ ] **Q-31** Teilnehmer-Token im Cookie; Wiedereinstieg nach Reload in den aktuellen Zustand.
- [ ] **Q-32** Moderationsansicht: Start, nächste Runde, Auflösen, Skip, Stopp; Anzeige „x von y haben getippt“.
- [ ] **Q-33** Rundenansicht Teilnehmende: Bild, Namensliste mit Suche, ein Tipp pro Runde, 60-s-Info-Countdown oben rechts.
- [ ] **Q-34** Live-Synchronisation per SSE: Zustandswechsel, Tipp-Zähler, Countdown-Start (Serverzeit), Heartbeat.
- [ ] **Q-35** Antwortzeit serverseitig messen (Rundenstart → Eingang des Tipps), nicht vom Client.
- [ ] **Q-36** Auflösung: Bild, richtiger Name, Begleittext, eigene Antwort richtig/falsch, Zwischenstand (Top 10 + eigener Platz).
- [ ] **Q-37** Endauswertung: Rangliste (Punkte, Treffer, Zeit), Siegerehrung Top 3.

### Epic 4 – API (MVP)

- [ ] **Q-40** REST-API `/api/v1` mit `Authorization: Bearer <QUIZ_API_TOKEN>`, JSON, Token-Vergleich in konstanter Zeit.
- [ ] **Q-41** Endpunkte: Quiz (CRUD), Personen (CRUD, Bulk), Bilder (Upload multipart, Metadaten, Reihenfolge, Löschen), Sticker (CRUD), Spielsteuerung (start/next/reveal/skip/stop), Ergebnisse (lesen).
- [ ] **Q-42** OpenAPI-Beschreibung im Repo + Beispiele mit `curl`.
- [ ] **Q-43** Kleines CLI (`cmd/quizctl`): Ordner mit Bildern + `quiz.yaml` (Datei → Person, Text) in einem Schritt hochladen.

### Epic 5 – Qualität und Betrieb (MVP)

- [ ] **Q-50** Tests: Wertung, Zustandsautomat der Runde, API-Auth, Löschen (keine Restdaten).
- [ ] **Q-51** Lasttest: 30 gleichzeitige SSE-Clients + Tipps im selben Sekundenfenster.
- [ ] **Q-52** Sicherheits-Header (CSP, keine externen Schriften/CDNs), CSRF-Schutz für Admin-Formulare.
- [ ] **Q-53** README: Betrieb auf VPS, ENV-Variablen, ghcr-Login, Cloudflare-Hinweise, Datenschutz-Hinweis.

### Später

- [ ] **Q-60** Präsentationsansicht für Bildschirmfreigabe (Bild groß, Zähler, Zwischenstand) getrennt von der Moderation.
- [ ] **Q-61** Ergebnisse als CSV/JSON exportieren.
- [ ] **Q-62** Quiz duplizieren / Personenliste aus anderem Quiz übernehmen.
- [ ] **Q-63** Weitere Sticker (eigene PNGs hochladen, Unschärfe-Pinsel als Alternative zum Smiley).
- [ ] **Q-64** Automatisches Löschen eines Quiz nach X Tagen (optional).
- [ ] **Q-65** Sounds/Animationen bei Auflösung und Siegerehrung.

## Offene Fragen

1. **Wertung**: Regel oben so ok?
2. **Tipp ändern**: Darf man seinen Tipp bis zur Auflösung ändern, oder zählt der erste?
3. **Tipps nach 60 s**: Weiter erlaubt bis zur Auflösung (dann ohne Zeitbonus) oder gesperrt?
4. **Begleittext**: Schon während der Runde als Hinweis zeigen oder erst bei der Auflösung?
5. **Personen**: Eigene Liste je Quiz (wird mit dem Quiz gelöscht) oder eine globale Liste für alle Quiz?
6. **Spätes Beitreten**: Darf man in ein laufendes Quiz einsteigen (verpasste Runden = 0 Punkte)?
7. **Startseite**: Nur Quiz zeigen, die der Admin „geöffnet“ hat, oder alle?
8. **VPS**: amd64 oder arm64?
9. **Präsentationsansicht** (Q-60): Teilst du beim Spielen deinen Bildschirm, sodass sie doch ins MVP gehört?
