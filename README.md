# quiz

Ein moderiertes Bilderrätsel fürs Team: alte Fotos erkennen, gemeinsam tippen und
am Ende die Rangliste feiern. Bis zu **30 Teilnehmende je Quiz**, ohne Konto.
Deutsch und Englisch, Desktop und Mobilgeräte; keine CDNs oder externen Schriften.
Go 1.27.4, templ, SQLite ohne CGO, Vanilla JavaScript.

## Lokal mit Docker Compose starten

Das Repository und das Container-Paket sind **privat**. Für den Download braucht
der VPS bzw. dein Rechner einen GitHub-PAT mit **`read:packages`** und Zugriff auf
das Paket. Den PAT nicht in Compose, Git oder Shell-History schreiben:

```sh
export GHCR_USER=daknoblo
read -rs GHCR_READ_TOKEN
printf '%s' "$GHCR_READ_TOKEN" | docker login ghcr.io -u "$GHCR_USER" --password-stdin
unset GHCR_READ_TOKEN
cp .env.example .env
openssl rand -hex 24  # separater Wert für QUIZ_ADMIN_PASSWORD
openssl rand -hex 32  # separater Wert für QUIZ_API_TOKEN
# Die beiden Werte in .env eintragen; .env ist von Git ausgeschlossen.
docker compose -f docker-compose.example.yml up -d
```

Danach: <http://localhost:8080>, Verwaltung: <http://localhost:8080/admin>.
Das Image ist ausschließlich **linux/amd64**; auf Apple Silicon benötigt Docker
die übliche amd64-Emulation und
`DOCKER_DEFAULT_PLATFORM=linux/amd64 docker compose -f docker-compose.example.yml up -d`.
Ohne Registry-Zugang kann man das Image selbst bauen:

```sh
docker build --platform linux/amd64 -t ghcr.io/daknoblo/quiz:dev .
docker compose -f docker-compose.example.yml up -d --pull never
```

Ein frisches, leeres Named Volume übernimmt `/data` samt Besitzer UID/GID `65532`
direkt aus dem Image; ein Init-Container ist nicht nötig. Die Anwendung läuft als
distroless/static nonroot, ohne Shell oder setuid-Binaries und ohne effektive
Linux-Capabilities. Sie schreibt ausschließlich ins Volume `quiz-data` unter
`/data`. Multipart-Uploads bleiben innerhalb des 13-MiB-Request-Limits im Speicher;
SQLite hält temporäre Tabellen und Sortierdaten durch `temp_store=MEMORY` im RAM.
Ein `/tmp`-Mount ist nicht erforderlich. Das Image funktioniert auch mit
optionalem `read_only: true`; Compose benötigt keine zusätzlichen
Security-Optionen.

**Nur bei Altbeständen:** Ein bereits vorhandenes root-eigenes Volume übernimmt
die neuen Image-Rechte nicht. Die App stoppen und den Besitzer einmalig korrigieren
(den tatsächlichen Volume-Namen aus `docker volume ls` einsetzen; Compose verwendet
normalerweise einen Projektpräfix wie `quiz-mvp_quiz-data`):

```sh
docker compose -f docker-compose.example.yml stop quiz
docker run --rm -v quiz-data:/data alpine chown -R 65532:65532 /data
docker compose -f docker-compose.example.yml up -d
```

Pro Daten-Volume genau **eine** App-Instanz betreiben; Live-Snapshots und
Admin-Sessions werden absichtlich nicht zwischen mehreren Prozessen geteilt.

## Ein Quiz durchführen

1. Oben rechts **Admin** öffnen und mit `QUIZ_ADMIN_PASSWORD` anmelden.
2. Quiz anlegen, Personen zeilenweise importieren, Bilder zuordnen und optional
   Begleittext ergänzen. JPEG, PNG und WebP, höchstens 12 MiB/30 Megapixel je Bild.
   Die Reihenfolge lässt sich ziehen oder mit den Pfeiltasten-Schaltflächen ändern.
3. Im Sticker-Editor Smileys auf Gesichter ziehen oder per Klick hinzufügen;
   mit Maus/Touch verschieben, per Regler vergrößern oder löschen. Großzügig
   abdecken: Nur der bedeckte Bereich ist verborgen. Die Vorschau im Editor ist
   ausdrücklich das **Admin-Original**, nicht die Bildschirmfreigabe.
4. Quiz **öffnen**, Teilnahmelink teilen und **Moderation** in einem eigenen
   Fenster öffnen. Für die Bildschirmfreigabe ausschließlich Moderation oder
   **Präsentation** verwenden, nie die Verwaltung mit Lösungen/Originalen.
5. Start → Auflösen → Nächste Runde. Überspringen gibt keine Punkte und verrät
   keine Lösung; Beenden überspringt eine noch aktive Runde und zeigt den Endstand.
   Nach der letzten aufgelösten Runde führt „Nächste Runde“ zur Siegerehrung.

Die Personenliste ist in jeder Runde gleich und alphabetisch sortiert. Personen,
Bilder, Zuordnungen und Sticker werden beim Start eingefroren; so kann die Liste
keine Hinweise liefern und eine laufende Runde nicht nachträglich verändert
werden. Später Beitretende starten in der aktuellen Runde, verpasste Runden zählen
null. „Schließen“ verhindert neue Beitritte, entfernt aber keine laufenden Spieler.

Ein Cookie stellt nach Reload oder Verbindungsabbruch dieselbe Teilnahme mit
allen Punkten wieder her. Cookies nicht löschen und denselben Browser nutzen.
Ein bereits belegter Name kann nicht übernommen werden. Der Admin kann eine
Teilnahme einschließlich aller Antworten/Punkte entfernen und den Namen freigeben.

**Wertung:** Je Treffer 1000 Punkte plus linear 0–500 Zeitbonus (0 Sekunden: 500;
ab 60 Sekunden: 0), auf ganze Punkte gerundet. Maßgeblich ist der Eingang des
**letzten** Tipps beim Server. Der Countdown ist nur Information: Ändern und Tippen
bleiben bis zur Admin-Auflösung erlaubt. Rangfolge laut Owner-Klarstellung:
**Treffer → Gesamtpunkte → geringere Gesamtzeit der Treffer**. Die ursprünglich
notierte Punkte-zuerst-Sortierung hätte mehr Treffer nicht zuverlässig bevorzugt.
Vollständiger Gleichstand teilt sich denselben Rang.

## Konfiguration

| Variable | Image-Default | Bedeutung |
|---|---|---|
| `QUIZ_ADDR` | `:8080` | HTTP-Listen-Adresse |
| `QUIZ_DATA_DIR` | `/data` | Dediziertes Verzeichnis für SQLite, WAL und Bilddateien |
| `QUIZ_ADMIN_PASSWORD` | erforderlich, mindestens 16 Bytes | Passwort für die Verwaltung |
| `QUIZ_API_TOKEN` | erforderlich, mindestens 32 Bytes | Separates administratives Bearer-Token |
| `QUIZ_BASE_URL` | nicht gesetzt | Exakte öffentliche Origin ohne Pfad, z. B. `https://quiz.example.org` |
| `TZ` | `Europe/Berlin` | Zeitzone des Prozesses; Zeitzonendaten sind ins Go-Binary eingebettet |

Das Image legt außerdem `USER 65532:65532`, `EXPOSE 8080`, `VOLUME /data` und den
HTTP-Healthcheck fest. Beim lokalen Go-Start ohne Image ist das Datenverzeichnis
standardmäßig `./data`, die Zeitzone kommt vom System.
Compose lädt Secrets und die deploymentspezifische Base-URL aus `.env`; die
Image-Defaults müssen dort nicht wiederholt werden. Fehlende, zu kurze oder
identische Zugangsdaten verhindern den Start mit einer expliziten Fehlermeldung
im App-Log.
Hinter Cloudflare **`QUIZ_BASE_URL=https://…` setzen**: Dies aktiviert `Secure`
auf den Cookies und legt die erwartete Origin für CSRF fest. Ohne Base-URL ist
lokales HTTP möglich. Forwarding-Header werden nicht blind vertraut.
Admin-Sessions sind zufällig, HttpOnly, SameSite=Strict, acht Stunden gültig und
nach Neustart ungültig. Teilnehmer-Cookies sind HttpOnly, SameSite=Lax und 30 Tage
gültig; ihre zufälligen 192-Bit-Tokens werden ausschließlich gehasht gespeichert.
Sprache ist ein gesondertes, nicht sensibles Präferenz-Cookie.

## VPS und Cloudflare

Auf dem amd64-VPS Docker/Compose installieren, Registry-Login ausführen und
`.env` mit restriktiven Dateirechten (`chmod 600 .env`) anlegen. In Produktion
`QUIZ_BASE_URL` auf die öffentliche HTTPS-Origin stellen. Compose veröffentlicht
`8080:8080` auf allen Host-Interfaces; es enthält keinen Traefik oder anderen
Proxy. Den Dienst über einen Cloudflare Tunnel oder einen bestehenden
Reverse-Proxy anbinden. Direkten öffentlichen Zugriff auf den Origin über
Host-/Provider-Firewall verhindern; Docker-Portfreigaben können einfache
UFW-Regeln umgehen. Bei einem Tunnel oder Proxy auf demselben Host kann die
Portzeile alternativ auf `"127.0.0.1:8080:8080"` eingeschränkt werden.
TLS endet vor dem Container, die Anwendung selbst spricht nur HTTP.

- **Caching umgehen:** Insbesondere `/public/*/events`, `/media/*`, `/admin*`
  und `/api/*` niemals cachen. Alle App-Antworten haben
  `Cache-Control: private, no-store`; keine „Cache Everything“-Regel darüberlegen.
  Keine Rocket-Loader-/Script-Umschreibung aktivieren.
- **SSE:** Proxy-Buffering ausschalten, Read-Timeout oberhalb von 30 Sekunden
  (z. B. 120 Sekunden). `X-Accel-Buffering: no` wird gesetzt. Heartbeats kommen
  alle **15 Sekunden**. `EventSource` verbindet automatisch neu und bekommt immer
  einen vollständigen, auf die eigene Teilnahme beschränkten Zustand.
- **Uploads:** Cloudflares 100-MB-Limit ist größer als unser 13-MiB-Request-Limit;
  das einzelne Bild ist auf 12 MiB begrenzt. Ein vorgeschalteter Proxy muss dies
  ebenfalls zulassen. Je Quiz höchstens 200 Bilder und 200 Antwortpersonen.
- **Rate-Limits:** 60 Beitrittsversuche je Origin-IP/10 Minuten, 10 Tipps je
  Teilnahme/Sekunde; fünf Login-Versuche je Origin-IP/15 Minuten, danach Sperre.
  Hinter einem Proxy teilen sich Clients dessen IP-Budget; 30 Beitritte sind
  dennoch möglich. Forwarding-IP-Header sind absichtlich nicht vertrauenswürdig.
  Maximal zwei SSE-Verbindungen pro Teilnahme, acht pro Admin-Session.

```sh
docker compose -f docker-compose.example.yml logs --tail=100 quiz
curl --fail http://127.0.0.1:8080/healthz
docker compose -f docker-compose.example.yml pull
docker compose -f docker-compose.example.yml up -d
```

`GET /healthz` prüft die Datenbank; auch der Container-Healthcheck nutzt diesen
Endpunkt. Bei einem Neustart bleiben Quiz, Rundenstartzeit, Teilnehmer und Tipps
in SQLite erhalten. Für konsistente Dateisicherungen die Anwendung kurz stoppen
und das komplette Daten-Volume einschließlich SQLite-Dateien sichern, danach
wieder starten. Sicherungen separat schützen, testen und zeitnah löschen.
`docker compose down` erhält das Volume; **`down -v` löscht alle Quizdaten**.

## REST-API

Vollständiger Vertrag: [`docs/openapi.yaml`](docs/openapi.yaml), Basis `/api/v1`.
Alle Endpunkte benötigen `Authorization: Bearer <QUIZ_API_TOKEN>`. Dieses Token
ist **administrativ** und darf nie an Teilnehmende oder in Browser-JavaScript.
Verglichen wird in konstanter Zeit; Fehler sind JSON mit `error` und passendem
HTTP-Status (400/401/403/404/409/413/429/500).
Unberechtigte Zugriffe auf Originale und Admin-Vorschaubilder liefern bewusst
404 statt einer Bestätigung, dass das Bild existiert.

| Ressourcen | Endpunkte |
|---|---|
| Quiz | `GET/POST /quizzes`, `GET/PUT/DELETE /quizzes/{quiz}` |
| Personen | `GET/POST …/persons`, `POST …/persons/bulk`, `GET/PUT/DELETE …/persons/{person}` |
| Bilder | `GET/POST …/images` (Upload multipart), `GET/PUT/DELETE …/images/{image}`, `PUT …/images/order` |
| Geschützte Admin-Bilder | `GET …/images/{image}/original`, `GET …/images/{image}/thumbnail` |
| Sticker | `GET/POST/PUT …/images/{image}/stickers`, `GET/PUT/DELETE …/stickers/{sticker}` |
| Moderation | `POST …/control/{start\|next\|reveal\|skip\|stop}` |
| Ergebnisse/Teilnahme | `GET …/results`, `GET …/participants`, `DELETE …/participants/{participant}` |

`PUT` auf Metadaten enthält Person-ID und Text; Quiz-Metadaten erlauben einzelne
Felder `title` und `open`. Löschen eines Quiz erfordert `?confirm=<quiz-id>`.
Stickerkoordinaten `x/y` sind relative Mittelpunkte (0–1), `size` ist der Durchmesser
relativ zur kürzeren Bildkante (0,03–1); maximal 32 Sticker, Typen `smile`, `cool`,
`neutral`. Die deckenden Smileys sind eigene, auf allen Systemen gleich gerenderte
Rasterformen, keine vom Betriebssystem abhängigen Emoji-Schriften.

```sh
export QUIZ_BASE_URL=http://localhost:8080
# QUIZ_API_TOKEN sicher aus .env/Secret-Store laden, nicht in Git eintragen.
curl --fail-with-body "$QUIZ_BASE_URL/api/v1/quizzes" \
  -H "Authorization: Bearer $QUIZ_API_TOKEN" \
  -H 'Content-Type: application/json' -d '{"title":"Teamrunde"}'
# IDs aus der Antwort verwenden:
curl --fail-with-body "$QUIZ_BASE_URL/api/v1/quizzes/$QUIZ_ID/persons/bulk" \
  -H "Authorization: Bearer $QUIZ_API_TOKEN" \
  -H 'Content-Type: application/json' -d '{"names":["Alice Example","Bert Example"]}'
curl --fail-with-body "$QUIZ_BASE_URL/api/v1/quizzes/$QUIZ_ID/images" \
  -H "Authorization: Bearer $QUIZ_API_TOKEN" \
  -F "person_id=$PERSON_ID" -F 'text=Ein altes Foto' -F 'file=@foto.jpg'
curl --fail-with-body "$QUIZ_BASE_URL/api/v1/quizzes/$QUIZ_ID/control/start" \
  -H "Authorization: Bearer $QUIZ_API_TOKEN" -X POST
```

Browser-Teilnahme verwendet gesonderte Cookie-geschützte Endpunkte unter
`/public/quizzes/{quiz}`: `POST /join`, `GET /state`, `GET /events` (SSE) und
`POST /answers` mit `round_id` und opakem `choice`. Diese haben weder Admin-CRUD
noch Steuerung. Öffentliche Antwort auf jeden gültigen Tipp ist bytegleich
`{"saved":true}` plus Zeilenumbruch, unabhängig von seiner Richtigkeit.

### Ordnerimport mit `quizctl`

```yaml
# bilder/quiz.yaml
title: Teamrunde
open: false
persons:
  - Alice Example
  - Bert Example
images:
  - file: alice.jpg
    person: Alice Example
    text: Ein altes Foto
    stickers:
      - kind: smile
        x: 0.5
        y: 0.35
        size: 0.3
  - file: bert.webp
    person: Bert Example
```

```sh
go build -o bin/quizctl ./cmd/quizctl
QUIZ_BASE_URL=http://localhost:8080 bin/quizctl -dir ./bilder
```

`QUIZ_API_TOKEN` muss gesetzt sein; alternativ zur Base-URL ist `-url` möglich.
Bildpersonen werden automatisch zur Personenliste ergänzt. Import prüft Manifest
und Dateigrenzen vor dem ersten Request, liest ausschließlich innerhalb des
Importordners (auch keine Symlink-Ausbrüche) und entfernt ein teilweise erstelltes
Quiz bei einem Fehler wieder. Fehlgeschlagene Bereinigung meldet ausdrücklich
die betroffene Quiz-ID. Die Manifest-Reihenfolge ist die Spielreihenfolge.

## Schutz vor Schummeln und Datenschutz

Vor der Auflösung verlassen weder Lösungszuordnung noch interne Lösungs-Person-ID
den Server: nicht im HTML, JSON, SSE, DOM oder Bild. Die **vollständige, unveränderte
Auswahlliste aller Namen** ist natürlich sichtbar (E6); ihre unabhängigen
Auswahl-Keys verraten nicht die Lösung. Der Leak-Test erlaubt ausschließlich
diese notwendige Liste und prüft darüber hinaus alle Antworten auf Name/ID,
Metadaten und korrektheitsabhängige Antwortbytes. Auch Originalzugriffe,
zukünftige/abgelaufene Bild-URLs und fremde Teilnahmen werden geprüft.

Uploads werden neu dekodiert, auf höchstens 2000 Pixel Kantenlänge verkleinert und
als deckendes PNG ohne EXIF, XMP, ICC oder eingebettete Vorschaubilder gespeichert.
Sticker werden auf dem Server **fest ins Spielbild eingerechnet**. Original und
Admin-Vorschau sind ausschließlich administrativ abrufbar. Öffentliche Bilder
nutzen zufällige 192-Bit-Runden-Capabilities, benötigen zusätzlich die passende
Teilnahme oder Admin-Session und sind nur für die aktuelle aktive/aufgelöste
Runde abrufbar. Sie enthalten keine Original-Dateinamen oder Inhalts-Hashes.
Die Verwaltung warnt vor Lösungsnamen im Begleittext; inhaltliche Hinweise,
erkennbare Hintergründe oder bereits gemachte Screenshots kann sie nicht verhindern.

**Vor dem Upload Einwilligung aller abgebildeten Personen einholen.** Bilder,
Begleittexte und Namen nur für dieses Quiz verwenden und danach das Quiz löschen.
Dies entfernt Bilder, Personen, Teilnehmer und Antworten samt Zuordnungen.
Eine bereits heruntergeladene Kopie und externe Backups lassen sich dadurch nicht
zurückrufen; auch Sicherungen gemäß vereinbarter Aufbewahrung löschen.
Keine Analyse-/Trackingdienste, kein externer Bilddienst. Cloudflare terminiert
jedoch TLS und verarbeitet als vorgeschalteter Anbieter Verbindungsdaten.
Ein Teilnahmelink ist kein Identitätsnachweis: Wer ihn erhält, kann mit einem
freien Namen beitreten. Deshalb nur im vorgesehenen Team verteilen.

## Entwicklung und Auslieferung

Go **1.27.4**, Docker und optional `golangci-lint` verwenden:

```sh
make generate  # templ v0.3.1100; generierte *_templ.go werden eingecheckt
make build
make test
make check
```

Die Tests decken unter anderem Wertung, Zustandsautomat, Auth/CSRF, Löschen,
Neustart-Persistenz, sauberen Server-Shutdown, 30 gleichzeitige SSE-Clients mit Tipps in einem Sekundenfenster
und einen echten 15-Sekunden-Heartbeat ab. Der Heartbeat-Test dauert entsprechend.
CI prüft zusätzlich generierte templ-Dateien, Formatierung, Vet, Lint,
Race-Detector, govulncheck und statischen Build. Auch Pull Requests bauen und
scannen das amd64-Image mit Trivy. `bash scripts/container-smoke.sh <image>`
startet es ohne Init-Container mit jeweils frischem Named Volume, einmal mit
`--read-only` und einmal ohne: Healthcheck, Quiz-/Personenerstellung, Bild-Upload
und Persistenz nach Neustart werden geprüft.

Push auf `develop` veröffentlicht nach Prüfungen **`ghcr.io/daknoblo/quiz:dev`**
und `:sha-dev-<short>`, Push auf `main` veröffentlicht `:latest`; Tags `vX.Y.Z`
erzeugen `:X.Y.Z` und `:X.Y`. Ausschließlich linux/amd64, mit SBOM/Provenance,
Trivy-Tabellenscan (Abbruch bei HIGH/CRITICAL, auch unbehobene) und
Container-Smoke-Test vor Veröffentlichung. Actions sind per Commit-SHA gepinnt.
Kein CodeQL und kein SARIF-Upload: Das private Repository hat kein GHAS.
Dependabot zielt für Go, Actions und Docker auf `develop`.

Bewusst nicht enthalten: CSV/JSON-Export als eigenes Feature, Quiz-Duplikation,
eigene Sticker/Unschärfe-Pinsel, automatische Löschfristen und Sounds/Animationen
(Q-61–Q-65). Das vollständige MVP steht in [`docs/BACKLOG.md`](docs/BACKLOG.md).
Lizenz: proprietär, alle Rechte vorbehalten; siehe [`LICENSE`](LICENSE).