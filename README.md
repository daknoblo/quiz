# quiz — Wer ist das?

[![CI](https://github.com/daknoblo/quiz/actions/workflows/ci.yml/badge.svg)](https://github.com/daknoblo/quiz/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/daknoblo/quiz)](https://github.com/daknoblo/quiz/releases/latest)
[![Go](https://img.shields.io/github/go-mod/go-version/daknoblo/quiz)](go.mod)
[![Lizenz: proprietär](https://img.shields.io/badge/lizenz-propriet%C3%A4r-lightgrey.svg)](LICENSE)
[![GHCR](https://img.shields.io/badge/ghcr.io-quiz-blue?logo=docker)](https://github.com/daknoblo/quiz/pkgs/container/quiz)
[![Doku](https://img.shields.io/badge/doku-docs%2F-b11f4b)](docs/installation.md)

Ein moderiertes Bilderrätsel fürs Team: alte Fotos erkennen, gemeinsam tippen und
am Ende die Rangliste feiern. Bis zu **30 Teilnehmer je Quiz**, ohne Konto.
Deutsch und Englisch, Desktop und Mobilgeräte; keine CDNs oder externen Schriften.
Go, templ, SQLite ohne CGO, Vanilla JavaScript; läuft als einzelner Container.

## Funktionen

- **Moderiertes Spiel:** Die Moderation startet Runden, löst auf, blättert zurück und
  zeigt am Ende die Siegerehrung; Teilnehmer folgen live auf ihrem Gerät.
- **Beitritt mit Quiz-ID und PIN**, Direktlink, QR-Code und fertige Teams-Kachel zum Teilen.
- **Faire Wertung:** Basispunkte, Zeitbonus, Rangfolge nach Treffern vor Tempo.
- **Bilder mit Abdeckung:** Sticker verdecken Gesichter; Teilnehmer sehen nie das Original,
  die Lösung erst nach der Auflösung.
- **Abschlussbericht als PDF** mit Originalbildern, allen Tipps, Podest und Rangliste
  (18 Fotos ≈ 4–5 MB).
- **Verwaltung** mit Gesamtübersicht (Quizze, Bilder, Speicher), **REST-API** und
  Ordnerimport (`quizctl`).

## Schnellstart

```sh
cp .env.example .env   # QUIZ_ADMIN_PASSWORD, QUIZ_API_TOKEN, QUIZ_BASE_URL setzen
docker compose -f docker-compose.example.yml up -d
```

Verwaltung unter `/admin`. Voraussetzungen, Reverse-Proxy und Cloudflare:
[Installation](docs/installation.md).

## Versionen und Kanäle

Das Image `ghcr.io/daknoblo/quiz` ist für **linux/amd64** und **linux/arm64** verfügbar.

| Tag | Kanal | Inhalt |
|---|---|---|
| `latest` | stable | zuletzt freigegebener Stand von `main` |
| `1.0.0`, `1.0` | stable | feste Version bzw. letzter Patch der Reihe |
| `dev` | dev | Stand von `develop`, kann unfertig sein |

Für den Betrieb eine feste Version setzen (`QUIZ_VERSION=1.0.0`). Alle Änderungen
stehen in den [Releases](https://github.com/daknoblo/quiz/releases); der Ablauf ist in
[Releases](docs/releasing.md) beschrieben.

## Dokumentation

| Thema | Inhalt |
|---|---|
| [Installation](docs/installation.md) | Docker Compose, VPS und Cloudflare, Betrieb, Updates |
| [Bedienung](docs/usage.md) | Quiz vorbereiten, moderieren, Wertung, Abschlussbericht |
| [Konfiguration](docs/configuration.md) | Umgebungsvariablen und Cookies |
| [REST-API](docs/api.md) | Endpunkte, Beispiele, `quizctl`; Vertrag in [`openapi.yaml`](docs/openapi.yaml) |
| [Sicherheit](docs/security.md) | Schutz vor Schummeln, Datenschutz, Rate-Limits |
| [Architektur](docs/architecture.md) | Bausteine, Daten, Live-Updates |
| [Entwicklung](docs/development.md) | Bauen, Tests, CI |
| [Releases](docs/releasing.md) | Kanäle, Versionen, Release-Ablauf |

Die Seiten lassen sich mit `tools/site` zu einer statischen Website rendern; sie wird
auf GitHub Pages veröffentlicht, sobald das Repository öffentlich ist.

## Datenschutz-Hinweis

Der Abschlussbericht und die Verwaltung enthalten die **unverdeckten Originalfotos**
und sind nur mit Admin-Session oder API-Token erreichbar. **Vor dem Upload die
Einwilligung aller abgebildeten Personen einholen**, siehe [Sicherheit](docs/security.md).

## Lizenz

Proprietär, alle Rechte vorbehalten; siehe [`LICENSE`](LICENSE). Das PDF bettet die
Go-Fonts ein (© 2016 Bigelow & Holmes Inc., BSD-artige Lizenz, Teil von `golang.org/x/image`).
