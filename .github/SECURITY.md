# Sicherheitsrichtlinie

## Unterstützte Versionen

Nur die jeweils neueste Version erhält Korrekturen, es gibt keine Backports.

| Version | Unterstützt |
| ------- | ----------- |
| 1.0.x   | ✅          |

Images liegen unter `ghcr.io/daknoblo/quiz`. `latest` folgt dem freigegebenen Stand
von `main`, `dev` folgt `develop` und ist nur zum Ausprobieren gedacht.

## Sicherheitslücke melden

Bitte **kein öffentliches Issue** für Sicherheitsprobleme eröffnen, sondern die
[private Meldung bei GitHub](https://github.com/daknoblo/quiz/security/advisories/new)
nutzen. Hilfreich: betroffene Version (Kachel „Übersicht aller Quizze“ in der
Verwaltung oder `quiz -version`), was ein Angreifer erreicht und welchen Zugriff er
dafür braucht, sowie Schritte zum Nachstellen. Bitte Tokens, Passwörter und URLs aus
Anhängen entfernen.

Das ist ein Nebenprojekt: Eine erste Antwort kann einige Wochen dauern.

## Bewusste Eigenschaften (keine Sicherheitslücken)

- **Die Quiz-ID ist kein Geheimnis, die vierstellige PIN nur eine Schranke.** Wer ID
  und PIN kennt, kann mit einem freien Namen beitreten. Rate-Limits bremsen das
  Raten, ersetzen aber keinen Login; ID und PIN nur im vorgesehenen Team verteilen.
- **Verwaltung und Abschlussbericht enthalten unverdeckte Originalfotos** und sind
  deshalb nur mit Admin-Session oder API-Token erreichbar. Heruntergeladene Berichte
  sind vertraulich zu behandeln.
- **Pro Datenverzeichnis genau eine Instanz**; Admin-Sessions liegen im Speicher.
- **TLS und Zugangsschutz gehören vor den Container** (Reverse-Proxy, Cloudflare).

Darüber hinausgehende Funde, etwa Zugriff auf Lösungen oder Originale ohne
Anmeldung, Umgehung der CSRF-Prüfung oder der Rate-Limits, sind willkommen. Details:
[Sicherheit](../docs/security.md).

## Was das Projekt selbst tut

Jede Änderung läuft durch CI (`go vet`, golangci-lint, Race-Tests, govulncheck) und
CodeQL. Images werden mit Trivy gescannt (Abbruch bei HIGH/CRITICAL) und vor der
Veröffentlichung im Container getestet. Dependabot hält Abhängigkeiten und Actions
aktuell; Secret-Scanning mit Push-Protection ist aktiviert.
