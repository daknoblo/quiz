# Architektur

quiz ist eine einzelne Go-Anwendung: ein statisch gebundenes Binary ohne CGO, das
HTML, JavaScript, Schriften und Zeitzonendaten eingebettet mitbringt. Es braucht
keine externen Dienste, CDNs oder Datenbankserver.

## Bausteine

| Pfad | Aufgabe |
|---|---|
| `cmd/quiz` | HTTP-Server, `-version`, `-healthcheck` |
| `cmd/container-init` | Entrypoint des Images: bereitet `/appdata` vor, wirft Rechte ab und startet `quiz` als nonroot (UID/GID 65532) |
| `cmd/quizctl` | Ordnerimport per REST-API (siehe [api.md](api.md)) |
| `internal/quiz` | Fachlogik und HTTP-Handler: Quiz-Zustandsautomat, Wertung, Auth, Rate-Limits, Bilder, Bericht, Statistik |
| `internal/web` | Seiten (templ), CSS und Vanilla-JavaScript als eingebettete Assets |
| `internal/stickers` | Serverseitig gezeichnete Abdeckungen (Smileys, Balken, Mosaik) |
| `internal/pdf` | Kleiner PDF-Schreiber für den Abschlussbericht (reines Go, Go-Fonts eingebettet) |
| `internal/importer` | Manifest- und Ordnerimport |
| `internal/buildinfo` | Version, Kanal und Commit des Builds |
| `tools/site` | Generator der Dokumentationsseite (eigenes Go-Modul) |

## Daten

Alles liegt unter einem Datenverzeichnis (`QUIZ_DATA_DIR`, im Image `/appdata`):

- `quiz.sqlite` (plus WAL): Quizze, Personen, Bilder-Metadaten, Teilnehmer, Runden
  und Tipps. Der Zugriff läuft über genau eine Verbindung; Änderungen sind
  Transaktionen. Das Schema wird beim Start automatisch angelegt bzw. migriert.
- `images/<quiz>/`: je Bild drei PNG-Dateien: das **Original** (höchstens 2000 px
  lange Kante, ohne Sticker, nur für Admin und Bericht), das **Spielbild** mit
  gerenderten Stickern und eine **Vorschau**. Teilnehmer sehen nie das Original.

Pro Datenverzeichnis läuft genau **eine** Instanz: Live-Zustand und Admin-Sessions
liegen bewusst im Speicher dieses Prozesses.

## Spielablauf und Live-Updates

Der Zustandsautomat (`lobby` → `question` → `revealed`/`skipped` → … → `finished`)
läuft serverseitig; der Server stempelt Rundenstart und Tippzeit. Browser erhalten
Änderungen per **Server-Sent Events** (Heartbeat alle 15 s, vollständiger Zustand
bei jedem Verbinden, je Teilnehmer auf die eigene Teilnahme beschränkt). Es gibt
keine WebSockets und keine Polling-Schleifen. Tipps sind opak (`choice`), die
Lösung verlässt den Server erst nach der Auflösung.

## Zugriff

| Wer | Mittel | Zugriff |
|---|---|---|
| Teilnehmer | Cookie nach Beitritt mit Quiz-ID und PIN | Spielzustand, Tipps, eigene Ergebnisse |
| Moderation/Admin | Session-Cookie (Passwort), CSRF-geschützt | Verwaltung, Moderation, Originale, Bericht |
| Automatisierung | `Authorization: Bearer <QUIZ_API_TOKEN>` | REST-API unter `/api/v1` |

Details zu Rate-Limits, Cookies und Schutzmaßnahmen: [security.md](security.md).

## Abschlussbericht

`GET …/report.pdf` erzeugt das PDF im Server: Die Originale werden als JPEG
(höchstens 1600 px bzw. 400 dpi der gedruckten Größe, mit Größenbudget) eingebettet,
Text steht in den eingebetteten Go-Fonts, die Fußzeile „Seite x von y“ setzt der
Schreiber selbst. So hängt das Ergebnis nicht vom Browser-Druckdialog ab und
bleibt klein (18 Fotos ≈ 4–5 MB).

## Container

Das Image basiert auf `gcr.io/distroless/static:nonroot` und enthält nur
`/app/quiz` und `/container-init`. Der Healthcheck ruft `/healthz` (prüft die
Datenbank) auf. Version, Kanal und Commit werden beim Build in das Binary
geschrieben und stehen in OCI-Labels, im Start-Log und in der Verwaltung.
