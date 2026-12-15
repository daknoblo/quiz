# Entwicklung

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

Veröffentlichung und Release-Ablauf stehen in [releasing.md](releasing.md): Push auf
`develop` ergibt `:dev`, Push auf `main` `:latest`, ein Tag `vX.Y.Z` auf `main` die
Version `:X.Y.Z` samt GitHub Release; jeweils für linux/amd64 und linux/arm64, mit
SBOM/Provenance, Trivy-Scan (Abbruch bei HIGH/CRITICAL, auch unbehobene) und
Container-Smoke-Test vor der Veröffentlichung. Pull Requests durchlaufen den
Release-Kandidaten-Build samt SBOM, Trivy und Smokes, veröffentlichen aber nichts.
Actions sind per Commit-SHA gepinnt. CodeQL analysiert Go-Code und Workflows
(bei jeder Änderung und wöchentlich), Dependabot zielt für Go, Actions und Docker
auf `develop`.

Die Dokumentation liegt als Markdown in `docs/`; `tools/site` rendert sie mit dem
README zu einer statischen Seite (`cd tools/site && go run . -repo ../.. -out ../../site`).

Bewusst nicht enthalten: CSV/JSON-Export als eigenes Feature, Quiz-Duplikation,
eigene Sticker/Unschärfe-Pinsel, automatische Löschfristen und Sounds/Animationen
(Q-61–Q-65). Das vollständige MVP steht im
[Backlog](https://github.com/daknoblo/quiz/blob/main/docs/BACKLOG.md).

Lizenz: [MIT](https://github.com/daknoblo/quiz/blob/main/LICENSE). Das PDF bettet die
Schriften „Go Regular“ und „Go Bold“ ein (© 2016 Bigelow & Holmes Inc., BSD-3-Clause-artige
Go-Fonts-Lizenz, Teil von `golang.org/x/image`); siehe
[Drittanbieter-Hinweise](https://github.com/daknoblo/quiz/blob/main/THIRD_PARTY_NOTICES.md).
