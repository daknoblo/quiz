# quiz

Ein moderiertes Bilderrätsel fürs Team: alte Fotos erkennen, gemeinsam tippen und
am Ende die Rangliste feiern. Bis zu **30 Teilnehmer je Quiz**, ohne Konto.
Deutsch und Englisch, Desktop und Mobilgeräte; keine CDNs oder externen Schriften.
Go 1.27.5, templ, SQLite ohne CGO, Vanilla JavaScript.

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
# Beide Werte und die öffentliche HTTPS-Origin in .env eintragen.
chmod 600 .env
docker network inspect docker_global >/dev/null 2>&1 || docker network create docker_global
docker compose -f docker-compose.example.yml up -d
```

Die öffentliche HTTPS-Origin führt zum Reverse-Proxy, Verwaltung unter `/admin`.
Ein Proxy im externen Netz `docker_global` erreicht **`quiz:8080`**; ihn separat
an dieses Netz anschließen. Der Host-Port **`127.0.0.1:8100`** ist ausschließlich
lokal erreichbar, nicht öffentlich. Für einen reinen lokalen HTTP-Test
`QUIZ_BASE_URL=http://127.0.0.1:8100` setzen und <http://127.0.0.1:8100> öffnen.
Das Image ist ausschließlich **linux/amd64**; auf Apple Silicon benötigt Docker
die übliche amd64-Emulation und
`DOCKER_DEFAULT_PLATFORM=linux/amd64 docker compose -f docker-compose.example.yml up -d`.
Ohne Registry-Zugang kann man das Image selbst bauen:

```sh
docker build --platform linux/amd64 -t ghcr.io/daknoblo/quiz:dev .
docker compose -f docker-compose.example.yml up -d --pull never
```

**Kein manuelles Anlegen oder Chownen von `./appdata` nötig.** Docker erstellt
einen fehlenden Bind-Mount als root. Der kleine Go-Entrypoint `/container-init`
(Muster aus `vorsorge`/`transfer`) startet deshalb kurz als root, legt das
Datenverzeichnis linksicher an und setzt rekursiv UID/GID `65532`: Verzeichnisse
0700, reguläre Dateien 0600. Symlinks (auch im Verzeichnispfad), mehrfach
hartverlinkte Dateien und Spezialdateien werden abgelehnt, nicht verfolgt.
Danach entfernt es Zusatzgruppen, setzt GID und UID auf 65532 und ersetzt sich
per `exec` durch `/app/quiz`. Der App-Prozess ist somit nonroot PID 1; es gibt
keinen root-HTTP-Server oder zusätzlichen Init-Container.

Ein explizites Nicht-root-`user:` überspringt die Vorbereitung und behält diese
Identität unverändert; dafür muss der Mount bereits für diese UID beschreibbar
sein. Named Volumes funktionieren ebenfalls mit automatischer Vorbereitung.
Bei Fehlern zu unsicheren Einträgen nicht einfach Daten löschen.
Die distroless-Anwendung enthält keine Shell oder setuid-Binaries und schreibt
ausschließlich unter **`/appdata`**. Multipart-Uploads bleiben innerhalb des
13-MiB-Request-Limits im Speicher. Das Compose-Beispiel begrenzt den Container
auf 1 GiB (`mem_limit: 1g`); ein 30-Megapixel-Bild mit 16 Bit je Kanal braucht
beim Dekodieren bis zu rund 0,7 GiB;
SQLite hält temporäre Tabellen und Sortierdaten durch `temp_store=MEMORY` im RAM.
`TMPDIR` und `SQLITE_TMPDIR` zeigen ebenfalls auf `/appdata`; ein `/tmp`-Mount
ist nicht erforderlich. Optionales `read_only: true` funktioniert mit dem
beschreibbaren Daten-Mount. Die Root-Init benötigt die normalen
`CHOWN`-/`DAC_OVERRIDE`-/`FOWNER`-/`SETUID`-/`SETGID`-Capabilities;
`cap_drop: [ALL]` setzt ein explizites Nicht-root-`user:` und passende Mount-Rechte
voraus. Es gibt noch keine produktive Installation, daher keine Datenmigration.

Beim Stoppen werden auch offene SSE-Verbindungen abgebrochen. Nach höchstens
fünf Sekunden schließt die App verbleibende HTTP-Verbindungen, wartet auf deren
Handler und schließt erst dann SQLite. Der Smoke-Test verlangt insgesamt unter
acht Sekunden; Dockers Standard von zehn Sekunden reicht ohne `stop_grace_period`.

Pro Daten-Volume genau **eine** App-Instanz betreiben; Live-Snapshots und
Admin-Sessions werden absichtlich nicht zwischen mehreren Prozessen geteilt.

## Ein Quiz durchführen

Die Startseite aktualisiert geöffnete Quiz und Teilnehmerzahlen alle fünf
Sekunden im Hintergrund, ohne Seitenreload. Beim Zurückkehren in den Tab wird
die Liste sofort aktualisiert.

1. Oben rechts **Admin** öffnen und mit `QUIZ_ADMIN_PASSWORD` anmelden.
2. Quiz anlegen und oben **Quiz-PIN** sowie **Bonus-Sekunden pro Bild** einstellen.
   Personen zeilenweise hinzufügen: Sie erscheinen direkt als Einträge in
   **Personen & Bildreihenfolge**. Dort je Person Bilder hochladen und Begleittext
   ergänzen. JPEG, PNG und WebP, höchstens 12 MiB/30 Megapixel je Bild.
   Namen, Texte und Einstellungen werden nach kurzer Tipp-Pause bzw. beim Verlassen
   des Feldes automatisch gespeichert; Fehler und noch ausstehende Änderungen
   werden angezeigt. Vor dem Verlassen mit ungespeicherten Änderungen wird gewarnt.
   Die gemeinsame Reihenfolge lässt sich ziehen, mit Pfeilen ändern oder vor dem
   Start per **„Zufällig mischen“** bei jedem Klick neu mischen.
3. Im Sticker-Editor Smileys auf Gesichter ziehen oder per Klick hinzufügen;
   mit Maus/Touch verschieben, per Regler vergrößern oder löschen. Großzügig
   abdecken: Nur der bedeckte Bereich ist verborgen. Die Vorschau im Editor ist
   ausdrücklich das **Admin-Original**, nicht die Bildschirmfreigabe.
   Das größere Editorfenster passt Bild und Bedienelemente ohne interne
   Scrollbalken an den verfügbaren Bildschirm an. Auf sehr kleinen, niedrigen
   Displays steht die gesamte Palette als kompakte Auswahl bereit.
4. Quiz **öffnen**, Teilnahmelink oder **QR-Code** teilen und **Moderation** in
   einem eigenen Fenster öffnen. Für die Bildschirmfreigabe ausschließlich die
   Moderation verwenden, nie die Verwaltung mit Lösungen/Originalen. Eine
   gesonderte Präsentationsansicht gibt es nicht mehr.
   Teilnahmelinks und QR-Codes für Admins und bereits beigetretene Teilnehmer
   enthalten einen geschützten Einladungscode statt einer lesbaren PIN;
   damit ist keine PIN-Eingabe nötig. Ein Klick auf den
   QR-Code öffnet eine mindestens doppelt große Ansicht mit **„QR-Code kopieren“**
   zum Einfügen als Bild im Chat. Bei fehlender Clipboard-Unterstützung bleibt
   **„Bild speichern“** verfügbar; Kopieren benötigt HTTPS oder einen lokalen
   sicheren Browser-Kontext.
5. Start → Auflösen → Nächste Runde. Überspringen gibt keine Punkte und verrät
   keine Lösung; Beenden überspringt eine noch aktive Runde und öffnet die Siegerehrung.
   Nach dem letzten aufgelösten Bild führt **„Zum Finale“** dorthin. Der letzte
   Zwischenstand wird bewusst nicht mehr ausgegeben, damit die Sieger nicht vorab
   feststehen. Über **„Nächsten Platz aufdecken“** gibt der Moderator die Plätze
   vom letzten bis zum ersten Rang frei; Gleichstände werden gemeinsam aufgedeckt.
   **„Runde neu starten“** entfernt nur Tipps und Punkte der aktuellen Bildrunde,
   startet deren Uhr neu und gibt das Bild erneut frei; frühere Runden bleiben
   erhalten. **„Gesamtes Quiz zurücksetzen“** entfernt alle Antworten/Punkte und
   bringt dieselben Teilnehmer wieder in die Lobby. Beide Aktionen benötigen
   eine ausdrückliche Bestätigung. Einzelne Teilnahmen können ebenfalls oben in
   den Einstellungen entfernt werden.

Die Personenliste ist in jeder Runde gleich und alphabetisch sortiert. Personen,
Bilder, Zuordnungen und Sticker werden beim Start eingefroren; so kann die Liste
keine Hinweise liefern und eine laufende Runde nicht nachträglich verändert
werden. Auch bei einem geteilten Direktlink geben neue Mitspielende zunächst
ihren Namen und die vierstellige PIN ein. **„Zum Quiz“** meldet sie an und bringt
sie in die **Lobby** mit Bildanzahl, Personenanzahl, aktueller Teilnehmerzahl und
Wertungsregeln. Erst der Moderator gibt das erste Bild frei; alle berechtigten
Teilnehmer erhalten es synchron per SSE. Wer während einer freigegebenen
Bildrunde neu beitritt, wartet bis zur nächsten Runde oder einer ausdrücklich
neu gestarteten Bildrunde. Das betrifft auch direkte Bildabrufe und eigene
Antwort-Requests: Die Sperre wird auf dem Server durchgesetzt.
Ein Reload stellt dieselbe Teilnahme wieder her, der Knopf „Quiz-Übersicht“
führt jederzeit zurück. Verpasste Runden zählen null.
„Schließen“ verhindert neue Beitritte, entfernt aber keine laufenden Spieler.

Admin-Anmeldung und Spielteilnahme sind getrennt: Wer als Admin selbst spielen
will, muss über den Teilnahmelink mit einem Spielernamen beitreten. Der
**Moderator beobachtet ohne eigene Wertung** und sieht dieselbe Quizansicht samt
Namensauswahl, ergänzt um die Steuerung; seine Auswahlfelder sind nicht bedienbar.
Auch die Antworten der Moderations-Steuerung enthalten keine vorzeitige Lösung.
Der Umschalter **„Original anzeigen“** wird erst nach der Auflösung aktiv.
Der entsprechende Moderations-Bildpfad verweigert Originalabrufe vorher und nach
einem Rundenwechsel auch serverseitig. Nach „Nächste Runde“ erscheint automatisch
wieder das gerenderte Rätselbild.

Nach jeder Auflösung sieht ein Teilnehmer seinen letzten Tipp, den richtigen
Namen, richtig/falsch bzw. „kein Tipp“, seine Reaktionszeit und die Verteilung
aus Basis- und Bonuspunkten. Richtige Tipps werden mit 🍾, falsche/verpasste mit 😢
markiert. **Auch falsche Tippzeiten bleiben gespeichert**; für den Rang-Tiebreaker
zählt weiterhin ausschließlich die Zeit richtiger Tipps.

Im Finale stehen die ersten drei Ränge auf einem Podest, weitere Spieler darunter.
Noch verdeckte Platzierungen werden weder als HTML noch in JSON/SSE an die
Teilnehmer- oder Moderationsansicht geschickt; auch Detail-Endpunkte bleiben
bis zur Freigabe gesperrt. Der Fortschritt wird in SQLite gespeichert und nach
Reload/Neustart fortgesetzt. Die Tabelle zeigt Treffer, Trefferzeit, Zeit aller
abgegebenen Tipps (auch falsche/übersprungene), Basis-, Bonus- und Gesamtpunkte.
**„Bilddetails“** schlüsselt jeden freigegebenen Spieler zusätzlich je Runde auf;
übersprungene Bilder verraten dabei keine Lösung.

QR-Codes werden ausschließlich lokal auf dem Server erzeugt und verweisen auf
den Teilnahmelink, ohne Teilnehmer-Tokens oder Spielernamen. **Öffentliche**
Links/QR-Codes für noch nicht beigetretene Besucher enthalten keinen Zugangscode.
Admins und bereits beigetretene Teilnehmer erhalten geschützte Einladungen,
auch in der Quiz-Übersicht und der öffentlichen Quiz-Liste nach erfolgtem Beitritt.
Im URL-Fragment steht ein undurchsichtiger Code (`#invite=…`), aus dem die PIN
nicht abgelesen werden kann. Er ist mit HMAC-SHA-256 an Quiz, aktuelle PIN und
den serverseitigen API-Schlüssel gebunden. Der Browser übernimmt ihn für den
Beitritt, zeigt im PIN-Feld nur eine Maskierung und entfernt das Fragment aus
der Adressleiste. Die PIN selbst muss dafür nicht an den Browser übertragen
werden. Ein Link oder QR-Code bleibt aber ein Zugangsschlüssel, kein
Identitätsnachweis. Das Fragment wird nicht als HTTP-URL an Server oder Proxy
geschickt. In Produktion muss
`QUIZ_BASE_URL` die öffentliche HTTPS-Origin enthalten, damit ein Smartphone
nicht auf einen internen Hostnamen oder `localhost` verwiesen wird.
Der Live-Status ist bei funktionierender Synchronisierung grün, bei
Verbindungsfehlern oder mehr als 35 Sekunden ohne Zustandsmeldung/Heartbeat rot.

Ein Cookie stellt nach Reload oder Verbindungsabbruch dieselbe Teilnahme mit
allen Punkten wieder her. Cookies nicht löschen und denselben Browser nutzen.
Ein bereits belegter Name kann nicht übernommen werden. Der Admin kann eine
Teilnahme einschließlich aller Antworten/Punkte entfernen und den Namen freigeben.

**Wertung:** Je Treffer 1000 Punkte plus linear 0–500 Zeitbonus (0 Sekunden: 500;
ab der konfigurierten Bonuszeit: 0), auf ganze Punkte gerundet. Je Quiz sind
**1–600 Sekunden pro Bild** einstellbar, standardmäßig 60 Sekunden. Bei 30 Sekunden
gibt es beispielsweise nach 15 Sekunden noch 250 Bonuspunkte und ab 30 Sekunden
keinen Bonus mehr. Die Bonuszeit wird beim Rundenstart eingefroren und kann nur
in der Lobby geändert werden. Maßgeblich ist der Eingang des
**letzten** Tipps beim Server. Der Countdown ist nur Information: Ändern und Tippen
bleiben bis zur Admin-Auflösung erlaubt. Rangfolge laut Owner-Klarstellung:
**Treffer → Gesamtpunkte → geringere Gesamtzeit der Treffer**. Die ursprünglich
notierte Punkte-zuerst-Sortierung hätte mehr Treffer nicht zuverlässig bevorzugt.
Vollständiger Gleichstand teilt sich denselben Rang.

## Konfiguration

| Variable | Image-Default | Bedeutung |
|---|---|---|
| `QUIZ_ADDR` | `:8080` | HTTP-Listen-Adresse |
| `QUIZ_DATA_DIR` | `/appdata` | Dediziertes Verzeichnis für SQLite, WAL und Bilddateien, automatisch für UID/GID 65532 vorbereitet |
| `QUIZ_ADMIN_PASSWORD` | erforderlich, mindestens 16 Bytes | Passwort für die Verwaltung |
| `QUIZ_API_TOKEN` | erforderlich, mindestens 32 Bytes | Separates administratives Bearer-Token |
| `QUIZ_BASE_URL` | nicht gesetzt | Exakte öffentliche Origin ohne Pfad, z. B. `https://quiz.example.org` |
| `TZ` | `Europe/Berlin` | Zeitzone des Prozesses; Zeitzonendaten sind ins Go-Binary eingebettet |
| `TMPDIR`, `SQLITE_TMPDIR` | `/appdata` | Fallback für temporäre Dateien im beschreibbaren Mount; bei eigenem Datenpfad ebenfalls anpassen |

Das Image legt `USER 0:0` nur für `/container-init`, `EXPOSE 8080`,
`VOLUME /appdata` und den HTTP-Healthcheck über `/container-init -healthcheck`
fest. Auch der Healthcheck wirft seine Rechte ab, ohne das laufende
Datenverzeichnis zu verändern. Beim lokalen Go-Start ist der Standard ebenfalls
`/appdata`; für Entwicklung z. B. `QUIZ_DATA_DIR=./appdata make run` setzen.
Die Zeitzone kommt ohne Image vom System.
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
`.env` mit restriktiven Dateirechten (`chmod 600 .env`) anlegen und
`QUIZ_BASE_URL` auf die öffentliche HTTPS-Origin stellen. Compose verlangt alle
drei Werte explizit und veröffentlicht nur `127.0.0.1:8100:8080`; es enthält
keinen Traefik oder anderen Proxy. Ein Container-Proxy erreicht `quiz:8080` über
das vorab erstellte externe Netz `docker_global`. Ein Tunnel oder Proxy auf
demselben Host kann `127.0.0.1:8100` verwenden. Direkten öffentlichen Zugriff
auf den Origin verhindern; den Proxy entsprechend absichern.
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
curl --fail http://127.0.0.1:8100/healthz
docker compose -f docker-compose.example.yml pull
docker compose -f docker-compose.example.yml up -d
```

`GET /healthz` prüft die Datenbank; auch der Container-Healthcheck nutzt diesen
Endpunkt. Bei einem Neustart bleiben Quiz, Rundenstartzeit, Teilnehmer und Tipps
in SQLite erhalten. Für konsistente Dateisicherungen die Anwendung kurz stoppen
und das komplette Daten-Volume einschließlich SQLite-Dateien sichern, danach
wieder starten. Sicherungen separat schützen, testen und zeitnah löschen.
`docker compose down` (auch mit `-v`) erhält den Bind-Mount `./appdata`.
**Das Löschen dieses Host-Verzeichnisses löscht alle Quizdaten.**
Bei optionalen Named Volumes löscht `down -v` dagegen deren Inhalte.

## REST-API

Vollständiger Vertrag: [`docs/openapi.yaml`](docs/openapi.yaml), Basis `/api/v1`.
Alle Endpunkte benötigen `Authorization: Bearer <QUIZ_API_TOKEN>`. Dieses Token
ist **administrativ** und darf nie an Teilnehmer oder in Browser-JavaScript.
Verglichen wird in konstanter Zeit; Fehler sind JSON mit `error` und passendem
HTTP-Status (400/401/403/404/409/410/413/429/500).
Unberechtigte Zugriffe auf Originale und Admin-Vorschaubilder liefern bewusst
404 statt einer Bestätigung, dass das Bild existiert.

| Ressourcen | Endpunkte |
|---|---|
| Quiz | `GET/POST /quizzes`, `GET/PUT/DELETE /quizzes/{quiz}` |
| Personen | `GET/POST …/persons`, `POST …/persons/bulk`, `GET/PUT/DELETE …/persons/{person}` |
| Bilder | `GET/POST …/images` (Upload multipart), `GET/PUT/DELETE …/images/{image}`, `PUT …/images/order` |
| Gemeinsame Reihenfolge | `PUT …/content/order` (Bild-IDs und Personen ohne Bild), `POST …/content/shuffle` |
| Teilen | `GET …/share` (Link mit Einladungscode), `GET …/qr?include_pin=1` (PNG mit Einladungscode; Parametername aus Kompatibilität) |
| Geschützte Admin-Bilder | `GET …/images/{image}/original`, `GET …/images/{image}/thumbnail` |
| Sticker | `GET/POST/PUT …/images/{image}/stickers`, `GET/PUT/DELETE …/stickers/{sticker}` |
| Moderation | `POST …/control/{start\|next\|reveal\|skip\|stop\|restart\|reset\|reveal-result}` |
| Ergebnisse/Teilnahme | `GET …/results`, `GET …/results/{participant}`, `GET …/participants`, `DELETE …/participants/{participant}` |

`PUT` auf Metadaten enthält Person-ID und Text; Quiz-Metadaten erlauben einzelne
Felder `title`, `open`, `pin` (genau vier Ziffern) und `bonus_seconds` (1–600).
Neue Quiz erhalten ohne PIN-Angabe eine zufällige PIN. Löschen eines Quiz erfordert
`?confirm=<quiz-id>`.
Stickerkoordinaten `x/y` sind relative Mittelpunkte (0–1), `size` ist der Durchmesser
relativ zur kürzeren Bildkante (0,03–1); maximal 32 Sticker.
Die Palette enthält **20 Varianten**: Lächeln, Sonnenbrille, neutral, Lachen,
Zwinkern, Herzaugen, überrascht, traurig, wütend, schlafend, Zunge, Party,
Mundschutz, Roboter, anonym, Fragezeichen, schwarzer Kreis, Quadrat, Balken und
Mosaikabdeckung. Die technischen `kind`-Werte stehen in OpenAPI.
Vorschau und Spielbild nutzen dieselben lokal gerenderten Formen, keine
externen Bilder oder vom Betriebssystem abhängigen Emoji-Schriften.
Auch die Mosaikabdeckung ist vollständig deckend und enthält keine aus dem
Original abgeleiteten Bildinformationen. Abdeckungen immer großzügig über die
Gesichter legen.

```sh
export QUIZ_BASE_URL=http://127.0.0.1:8100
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
`POST /answers` mit `round_id` und opakem `choice`. `POST /join` benötigt
`name` und entweder `pin` oder einen gültigen `invite`-Code. Diese
Endpunkte haben weder Admin-CRUD
noch Steuerung. Öffentliche Antwort auf jeden gültigen Tipp ist bytegleich
`{"saved":true}` plus Zeilenumbruch, unabhängig von seiner Richtigkeit.
`GET /public/quizzes/{quiz}` liefert die lösungsfreie Quiz-Übersicht,
`GET /public/quizzes/{quiz}/qr` den QR-Code als PNG. Geschlossene Quiz sind nur
für bereits Beigetretene und Admins sichtbar. Moderations-Zustand und -SSE liegen
separat unter `/moderate/{quiz}/state` bzw. `/events` und benötigen eine
Admin-Session; Admin-Cookies allein ersetzen keine Teilnehmer-Anmeldung.
`include_pin=1` ist nur nach Quiz-Beitritt, mit Admin-Session oder gültigem API-Token erlaubt,
niemals anonym. Nach zehn falschen PINs je Quiz/Origin-IP wird der Beitritt
für zehn Minuten gesperrt. Eine PIN-Änderung beendet bestehende Teilnahmen
nicht; diese können vom Admin gezielt entfernt werden.
`GET /public/quizzes/{quiz}/share` liefert nach Beitritt den geschützten
Einladungslink; solche Links werden auch im eigenen Zustand/SSE aktualisiert.
Ungültige/geänderte Einladungscodes liefern HTTP 410; die UI bietet dann die
manuelle PIN-Eingabe an. PIN- oder API-Token-Rotation macht bisherige
Einladungscodes ungültig, bestehende Teilnehmer-Cookies bleiben gültig.
Alte Links mit `#pin=…` funktionieren weiterhin, enthalten jedoch nach wie vor
eine lesbare PIN; sie müssen durch neu kopierte Einladungslinks ersetzt werden.
`GET …/results/{participant}` ist unter `/public/quizzes/{quiz}` bzw.
`/moderate/{quiz}` nur für bereits aufgedeckte Finalplätze zugänglich.
Die administrative Bearer-API bleibt für den Owner vollständig lesbar.

### Ordnerimport mit `quizctl`

```yaml
# bilder/quiz.yaml
title: Teamrunde
open: false
pin: "0123"  # optional; sonst zufällig erzeugt
bonus_seconds: 30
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
QUIZ_BASE_URL=http://127.0.0.1:8100 bin/quizctl -dir ./bilder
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
freien Namen und gültiger PIN beitreten. Ein Link/QR-Code mit Einladungscode ist selbst
eine Zugangseinladung. Die vierstellige PIN ist eine zusätzliche Schranke
mit Rate-Limit, kein Ersatz für einen starken Login. Deshalb nur im vorgesehenen
Team verteilen und Links/QR-Bilder mit PIN nicht öffentlich veröffentlichen.
Vorhandene Quiz erhalten beim ersten Start dieser Version automatisch eine
zufällige PIN und behalten ihre bisherige Bonuszeit von 60 Sekunden. Die PIN
steht anschließend in den Admin-Einstellungen; alte Links ohne PIN verlangen
nun eine manuelle Eingabe. Bilder, Teilnahmen und bisherige Ergebnisse bleiben erhalten.
Vor dem Upgrade eine Sicherung anlegen. Ältere Images kennen die neuen Einstellungen
nicht; ein Rollback sollte deshalb zusammen mit der passenden Datensicherung erfolgen.

## Entwicklung und Auslieferung

Go **1.27.5**, Docker und optional `golangci-lint` verwenden:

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
prüft die exakte Compose-Konfiguration einschließlich Pflichtvariablen und
externem Netz (ohne eine echte Netzwerkverbindung dafür zu benötigen).
Es startet vier Container mit frischem Bind-Mount bzw. Named Volume, jeweils mit
und ohne `--read-only`, ohne `/tmp`-tmpfs: tatsächliche App-UID/GID, Healthcheck,
SQLite-Datei, Quiz/Person/Bild-Upload, offene SSE-Verbindung beim Stoppen unter
acht Sekunden inklusive SQLite-Close und Persistenz nach Neustart. Ein
Docker-erstellter root-eigener Bind-Mount benötigt keine Vorbereitung; zusätzlich
wird ein absichtlich auf root zurückgesetzter Datenbaum geprüft. Zwei weitere
Fälle prüfen den Nicht-root-Bypass mit beschreibbarem bzw. unbeschreibbarem Mount.
Beide Readiness-Prüfungen wiederholen auch vorübergehende Verbindungsabbrüche vor
dem HTTP-Start (unverändert 30 Wiederholungen und 60 Sekunden Retry-Fenster);
HTTP-Erfolg und `/healthz` mit `status: "ok"` bleiben erforderlich.
Diese Smokes benötigen rootful Docker unter Linux sowie root oder
passwortloses `sudo` für absichtlich falsch zugeordnete Testdateien und Cleanup;
der normale Betrieb benötigt keine Host-Rechtebefehle.

Push auf `develop` veröffentlicht nach Prüfungen **`ghcr.io/daknoblo/quiz:dev`**
und `:sha-dev-<short>`, Push auf `main` veröffentlicht `:latest`; Tags `vX.Y.Z`
erzeugen `:X.Y.Z` und `:X.Y`. Ausschließlich linux/amd64, mit SBOM/Provenance,
Trivy-Tabellenscan (Abbruch bei HIGH/CRITICAL, auch unbehobene) und
Container-Smoke-Test vor Veröffentlichung. Pull Requests durchlaufen auch den
Release-Kandidaten-Build samt SBOM, Trivy und Smokes, veröffentlichen aber keine
Images und melden sich nicht an der Registry an. Actions sind per Commit-SHA gepinnt.
Kein CodeQL und kein SARIF-Upload: Das private Repository hat kein GHAS.
Dependabot zielt für Go, Actions und Docker auf `develop`.

Bewusst nicht enthalten: CSV/JSON-Export als eigenes Feature, Quiz-Duplikation,
eigene Sticker/Unschärfe-Pinsel, automatische Löschfristen und Sounds/Animationen
(Q-61–Q-65). Das vollständige MVP steht in [`docs/BACKLOG.md`](docs/BACKLOG.md).
Lizenz: proprietär, alle Rechte vorbehalten; siehe [`LICENSE`](LICENSE).