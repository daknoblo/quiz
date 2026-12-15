# Konfiguration

| Variable | Image-Default | Bedeutung |
|---|---|---|
| `QUIZ_ADDR` | `:8080` | HTTP-Listen-Adresse |
| `QUIZ_DATA_DIR` | `/appdata` | Dediziertes Verzeichnis für SQLite, WAL und Bilddateien, automatisch für UID/GID 65532 vorbereitet |
| `QUIZ_ADMIN_PASSWORD` | erforderlich, mindestens 16 Bytes | Passwort für die Verwaltung |
| `QUIZ_API_TOKEN` | erforderlich, mindestens 32 Bytes | Separates administratives Bearer-Token |
| `QUIZ_BASE_URL` | nicht gesetzt | Exakte öffentliche Origin ohne Pfad, z. B. `https://quiz.example.org` |
| `QUIZ_TRUSTED_PROXIES` | `loopback,private` | Peers, deren Client-IP-Header ausgewertet wird: IPs, CIDRs sowie die Schlüsselwörter `loopback` (127.0.0.0/8, ::1) und `private` (RFC 1918, fc00::/7); `none` vertraut keinem Proxy |
| `QUIZ_CLIENT_IP_HEADER` | `CF-Connecting-IP` | Header mit der echten Client-IP; `none` schaltet die Auswertung ab |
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
lokales HTTP möglich.
Admin-Sessions sind zufällig, HttpOnly, SameSite=Strict, acht Stunden gültig und
nach Neustart ungültig. Teilnehmer-Cookies sind HttpOnly, SameSite=Lax und 30 Tage
gültig; ihre zufälligen 192-Bit-Tokens werden ausschließlich gehasht gespeichert.
Sprache ist ein gesondertes, nicht sensibles Präferenz-Cookie.
