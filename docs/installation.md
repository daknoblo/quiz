# Installation

quiz läuft als einzelner Container (Go-Binary mit SQLite, ohne CGO) hinter einem
Reverse-Proxy mit TLS. Das Image gibt es als [Container-Paket auf GitHub](https://github.com/daknoblo/quiz/pkgs/container/quiz)
für **linux/amd64** und **linux/arm64**.

## Lokal mit Docker Compose starten

Ist das Container-Paket öffentlich, genügt `docker compose pull`. Bei einem
**privaten** Paket braucht der VPS bzw. dein Rechner für den Download einen
GitHub-PAT mit **`read:packages`** und Zugriff auf das Paket. Den PAT nicht in
Compose, Git oder Shell-History schreiben:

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
Das Image ist ein Multi-Arch-Image; Docker wählt auf amd64 (Intel/AMD) und arm64
(Apple Silicon, Raspberry Pi, ARM-VPS) automatisch die passende Variante.
Der Image-Tag steht in `QUIZ_VERSION` (Standard `latest`, siehe
[Versionen und Updates](#versionen-und-updates)). Ohne Registry-Zugang kann man das Image selbst bauen:

```sh
docker build -t ghcr.io/daknoblo/quiz:local .
QUIZ_VERSION=local docker compose -f docker-compose.example.yml up -d --pull never
```

**Kein manuelles Anlegen oder Chownen von `./appdata` nötig.** Docker erstellt
einen fehlenden Bind-Mount als root. Der kleine Go-Entrypoint `/container-init`
(Muster wie in [transfer](https://github.com/daknoblo/transfer)) startet deshalb kurz als root, legt das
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
voraus. Datenbankänderungen werden beim Start automatisch migriert; vor jedem Update eine Sicherung anlegen.

Beim Stoppen werden auch offene SSE-Verbindungen abgebrochen. Nach höchstens
fünf Sekunden schließt die App verbleibende HTTP-Verbindungen, wartet auf deren
Handler und schließt erst dann SQLite. Der Smoke-Test verlangt insgesamt unter
acht Sekunden; Dockers Standard von zehn Sekunden reicht ohne `stop_grace_period`.

Pro Daten-Volume genau **eine** App-Instanz betreiben; Live-Snapshots und
Admin-Sessions werden absichtlich nicht zwischen mehreren Prozessen geteilt.

## VPS und Cloudflare

Auf dem VPS (amd64 oder arm64) Docker/Compose installieren, Registry-Login ausführen und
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
- **Echte Client-IP:** Rate-Limits gelten je Client-IP. Die App wertet
  `CF-Connecting-IP` (`QUIZ_CLIENT_IP_HEADER`) **nur** aus, wenn die
  TCP-Verbindung von einem vertrauenswürdigen Proxy kommt
  (`QUIZ_TRUSTED_PROXIES`). Im Image sind das Loopback und private Adressbereiche
  (127.0.0.0/8, ::1, 10/8, 172.16/12, 192.168/16, fc00::/7), weil der Container nur
  über `127.0.0.1` und das interne Docker-Netz erreichbar ist; die Compose-Datei
  braucht dafür keine Einstellung. Der Header muss genau eine gültige IP enthalten
  (`netip.ParseAddr`), sonst wird er ignoriert; `X-Forwarded-For` wird nie
  ausgewertet. IPv6-Clients zählen je /64. **Voraussetzung:** Der Origin ist nur
  über Cloudflare bzw. den Proxy erreichbar. Wer den Origin direkt aus einem
  privaten Netz erreicht, könnte sonst eine beliebige Client-IP angeben und
  Limits umgehen. Mit `QUIZ_TRUSTED_PROXIES=none` (oder `QUIZ_CLIENT_IP_HEADER=none`)
  zählt stets die Peer-Adresse. Cloudflare Access darf aus bleiben; die App
  ist ohne Zugangsschutz öffentlich, geschützt durch Quiz-ID und PIN.
- **Rate-Limits (nur Fehlversuche zählen):** Beitritt je Client-IP und Quiz-ID
  30 Fehlversuche/10 Minuten, je Client-IP über alle IDs 60/10 Minuten (bremst das
  Durchprobieren von IDs) und je Quiz-ID insgesamt 200/Stunde (bremst
  PIN-Raten über viele IPs). Erfolgreiche Beitritte und Reloads verbrauchen kein
  Budget, daher funktionieren 30 Beitritte hinter derselben Büro-NAT-Adresse
  samt Tippfehlern. Unbekannte ID und falsche PIN sind nicht unterscheidbar
  (HTTP 403, gleiche Meldung; 429 bei Sperre gilt für beide gleich). Eine Sperre
  trifft nur den Fehlversucher; während sie gilt, wird auch eine richtige PIN
  dieser IP abgewiesen. Der quizweite Deckel sperrt dagegen alle neuen Beitritte
  zu diesem Quiz bis zum Ablauf, wenn er erreicht ist. Admin-Login: fünf Versuche je Client-IP/15
  Minuten; 10 Tipps je Teilnahme/Sekunde. Maximal zwei
  SSE-Verbindungen pro Teilnahme, acht pro Admin-Session.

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

## Versionen und Updates

| Tag | Inhalt | Verwendung |
|---|---|---|
| `latest` | aktueller **stable**-Stand von `main` (zuletzt freigegebene Version) | Standard für den Betrieb |
| `1.0.0` | genau diese Version (`vX.Y.Z`-Tag) | feste Version, empfohlen für reproduzierbare Installationen |
| `1.0` | letzte Patch-Version von 1.0 | automatische Bugfix-Updates |
| `dev` | aktueller Stand von `develop` | nur zum Ausprobieren, kann unfertig sein |
| `sha-<commit>` / `sha-dev-<commit>` | exakter Commit von `main` bzw. `develop` | Fehlersuche, Rollback |

Die laufende Version zeigt die Verwaltung in der Kachel **Übersicht aller Quizze**
(Version, Kanal, Commit), `quiz -version` und das Start-Log. Für ein Update vorher
die Daten sichern (siehe oben), dann:

```sh
QUIZ_VERSION=1.0.0 docker compose -f docker-compose.example.yml pull
QUIZ_VERSION=1.0.0 docker compose -f docker-compose.example.yml up -d
```

(`QUIZ_VERSION` alternativ in `.env` setzen.) Ein Rollback ist die Rückkehr zum
vorherigen Tag zusammen mit der passenden Datensicherung. Alle Änderungen stehen in
den [Release-Notizen auf GitHub](https://github.com/daknoblo/quiz/releases); den
Ablauf der Veröffentlichung beschreibt [releasing.md](releasing.md).
