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

Es gibt **keine öffentliche Quiz-Liste**. Die Startseite fragt zuerst nach der
**Quiz-ID**, danach nach **PIN** und **Spielername**. Wer weder ID noch PIN
kennt, sieht weder Titel noch Teilnehmerzahlen noch sonst etwas über ein Quiz.

1. Oben rechts **Admin** öffnen und mit `QUIZ_ADMIN_PASSWORD` anmelden.
2. Quiz anlegen und oben **Quiz-PIN** sowie **Bonus-Sekunden pro Bild** einstellen.
   Es gibt zwei gleichwertige Wege, jederzeit nutzbar: **„Person mit Bild
   hinzufügen“** (Name neu oder aus den vorhandenen Personen, Bild, optionaler
   Begleittext in einem Schritt) und **„Namen nur als Antwortoption hinzufügen“**
   (zeilenweise, bereits vorhandene Namen werden übersprungen). Personen ohne Bild stehen kompakt im
   einklappbaren Bereich **„Weitere Namen – nur als Antwortoption“** unter der Liste
   (umbenennen, entfernen oder ein Bild hochladen; mit Bild wandert die Person ans
   Ende der Bildreihenfolge). **Personen & Bildreihenfolge** enthält nur Bilder:
   Begleittext ergänzen, Sticker bearbeiten, weitere Bilder hochladen. JPEG, PNG und WebP, höchstens 12 MiB/30 Megapixel je Bild.
   Namen, Texte und Einstellungen werden nach kurzer Tipp-Pause bzw. beim Verlassen
   des Feldes automatisch gespeichert; Fehler und noch ausstehende Änderungen
   werden angezeigt. Vor dem Verlassen mit ungespeicherten Änderungen wird gewarnt.
   Die Bildreihenfolge lässt sich ziehen, mit Pfeilen ändern oder vor dem
   Start per **„Zufällig mischen“** bei jedem Klick neu mischen. Im Spiel bleiben
   alle Personen, auch ohne Bild, Antwortoptionen; Runden entstehen nur aus Bildern.
3. Im Sticker-Editor Smileys auf Gesichter ziehen oder per Klick hinzufügen;
   mit Maus/Touch verschieben, per Regler vergrößern oder löschen. Großzügig
   abdecken: Nur der bedeckte Bereich ist verborgen. Die Vorschau im Editor ist
   ausdrücklich das **Admin-Original**, nicht die Bildschirmfreigabe.
   Das größere Editorfenster passt Bild und Bedienelemente ohne interne
   Scrollbalken an den verfügbaren Bildschirm an. Auf sehr kleinen, niedrigen
   Displays steht die gesamte Palette als kompakte Auswahl bereit.
4. Quiz **öffnen** („Beitritt geöffnet“), dann **Teilen** (QR-Code anklicken oder
   **„Teilen …“**) und **Moderation** in einem eigenen Fenster öffnen. Für die
   Bildschirmfreigabe ausschließlich die Moderation verwenden, nie die Verwaltung
   mit Lösungen/Originalen. Eine gesonderte Präsentationsansicht gibt es nicht mehr.
   Der Teilen-Dialog zeigt links den QR-Code zum Scannen vom Bildschirm und rechts
   die **Teams-Kachel**: eine kompakte Karte im Stil der App (Akzentfarbe) mit
   Quiz-Titel, anklickbarem Direktlink, QR-Code sowie **Quiz-ID** und **PIN** in
   großer Schrift. Die Vorschau ist dieselbe Karte, die kopiert wird.
   - **„Kachel kopieren“** (Hauptbutton) legt `text/html` (einfache Tabelle mit
     Inline-Styles, QR-Code als eingebettete `data:`-PNG-URI, Link als `<a href>`)
     und `text/plain` in die Zwischenablage; im Teams-Chat mit Strg+V einfügen.
   - **„Als Bild kopieren“** legt die Karte als `image/png` (Canvas) ab, für Chats,
     die kein Rich-Text-HTML übernehmen. Der Link ist dann Teil des Bildes, nicht
     klickbar. Der Button fehlt, wenn der Browser kein Bild-Kopieren erlaubt.
   - **„Nur Text kopieren“** ist der bisherige Weg (Plain Text plus HTML mit Link).
   Jeder Button bestätigt mit „Kopiert ✓“. Die Kachel enthält keine externen
   Ressourcen und funktioniert ohne Login oder Netz; die PIN steht nur in der
   Admin-Kachel und nie in einer URL. Die CSP bleibt unverändert (Stile werden per
   CSSOM gesetzt, die Vorschau zeigt den QR-Code per `blob:`).
   Bewusst **nicht** in einem einzigen Clipboard-Eintrag kombiniert: Liegen HTML und
   PNG gleichzeitig vor, wählt der Zieleditor selbst, und Teams bevorzugt in manchen
   Clients das Bild, womit der Link nicht mehr klickbar wäre. Ob Teams (Web/Desktop)
   `data:`-Bilder im eingefügten HTML übernimmt, ist von Microsoft nicht dokumentiert
   und je nach Client verschieden; dann bleiben Titel, Link, ID und PIN als Text
   erhalten, und „Als Bild kopieren“ liefert die komplette Karte. Getestet wurde das
   Einfügen in Microsoft Edge (Chromium) in einem `contenteditable`-Editor.
   Der Text von „Nur Text kopieren“:

   ```text
   Quiz: Teamrunde
   Link: https://quiz.example.org/q/K7M-4QX
   Quiz-ID: K7M-4QX
   PIN: 0123
   ```

   Ohne Zwischenablage-API (z. B. HTTP statt HTTPS) markiert der Dialog den
   Text zum manuellen Kopieren mit Strg+C. Die Moderationsansicht und der Dialog für
   Teilnehmer zeigen QR-Code, Quiz-ID und Link, **nie die PIN**; deren Kopier-Text
   enthält entsprechend keine PIN-Zeile.
   Die Moderations-Steuerung bleibt in jeder Breite **einzeilig** und ist dreigeteilt:
   links **Start**, mittig zentriert **Zurück · Auflösen · Original anzeigen ·
   Nächstes Bild** (Ablauf ist farbig hervorgehoben, Auflösen und Original
   anzeigen liegen direkt nebeneinander), rechts in Rot die destruktiven Aktionen
   (Beenden, Runde neu starten, Quiz zurücksetzen). Jeder Button hat ein lokales
   Inline-SVG-Icon; bei wenig Platz entfallen zuerst die Texte der rechten und
   linken Gruppe, dann die der mittleren (Icon mit Tooltip und `aria-label`
   bleibt). Deaktivierte Buttons erscheinen grau mit gestrichelter Kontur; die
   Bestätigungen für Neustart, Zurücksetzen und Beenden bleiben.
5. Start → Auflösen → Nächstes Bild. **„Nächstes Bild“** bei einer noch nicht
   aufgelösten Runde überspringt sie (nach Rückfrage „Runde ohne Auflösung
   überspringen?“): Das gibt keine Punkte und verrät keine Lösung. Bei einer
   aufgelösten oder übersprungenen Runde startet es die nächste. Beenden überspringt
   eine noch aktive Runde und öffnet die Siegerehrung.
   Nach dem letzten aufgelösten Bild führt **„Zum Finale“** dorthin. Über
   **„Nächsten Platz aufdecken“** gibt der Moderator die Plätze
   vom letzten bis zum ersten Rang frei; Gleichstände werden gemeinsam aufgedeckt.
   **„Runde neu starten“** entfernt nur Tipps und Punkte der aktuellen Bildrunde,
   startet deren Uhr neu und gibt das Bild erneut frei; frühere Runden bleiben
   erhalten. **„Gesamtes Quiz zurücksetzen“** entfernt alle Antworten/Punkte und
   bringt dieselben Teilnehmer wieder in die Lobby. Beide Aktionen benötigen
   eine ausdrückliche Bestätigung. Einzelne Teilnahmen können ebenfalls oben in
   den Einstellungen entfernt werden.
6. **Zurück** zeigt auf allen Bildschirmen die vorherige Runde erneut, aufgelöst
   (Bild mit Lösung und Kurzübersicht), als reine Rückblick-Ansicht: keine erneute
   Abstimmung, Punkte und Rangfolge bleiben unverändert, Teilnehmer-Geräte folgen
   der Moderationsansicht und dürfen nicht tippen. Mehrfaches Zurück geht bis zum
   ersten Bild; **Nächstes Bild** blättert wieder vorwärts bis zur aktuellen Runde
   und startet erst danach eine neue. Eine übersprungene Runde erscheint im
   Rückblick ohne Bild und ohne Lösung („nicht gewertet“). Zurück ist nur
   zwischen den Runden möglich (nach Auflösen oder Überspringen), nie während
   eine Runde läuft, damit niemandem Tippzeit verloren geht; Auflösen, Überspringen
   und Rundenneustart sind im Rückblick gesperrt.
7. **Kurzübersicht statt Zwischenstand:** Nach jeder Auflösung zeigt die App
   keine Gesamt-Rangliste, sondern die Übersicht dieser Runde: die fünf
   schnellsten richtigen Tipps mit Name, Zeit (eine Nachkommastelle) und Punkten
   dieser Runde sowie „x von y richtig“ (y = alle Teilnehmer; bei gleicher Zeit
   teilen sich Tipps den Platz und stehen alphabetisch). Teilnehmer sehen zusätzlich ihr eigenes Ergebnis der Runde
   (richtig/falsch, Zeit, Punkte), aber keinen Gesamtplatz. Die Gesamt-Rangliste
   erscheint erst in der Siegerehrung.
8. **Abschlussbericht:** In der Siegerehrung lädt **„PDF herunterladen“**
   (nur Moderation/Admin, nach dem letzten aufgedeckten Platz; nie für Teilnehmer)
   den Bericht als A4-PDF: Deckblatt (Titel, Datum, Teilnehmer, Bilder), je Bild
   eine Seite mit dem Originalbild ohne Sticker, richtigem Namen, Begleittext und
   den Tipps aller Teilnehmer (richtig vor falsch, dann nach Zeit, „Kein Tipp“
   ebenfalls; übersprungene Runden sind gekennzeichnet), zuletzt Podest und
   vollständige Rangliste. Lange Tipp-Tabellen laufen auf Folgeseiten weiter und
   wiederholen den Tabellenkopf. Der Server erzeugt das PDF selbst (reines Go, keine
   Browser- oder CGO-Abhängigkeit): Es enthält **nur** den Bericht und unten mittig
   „Seite x von y“ – keine URL, kein Datum und keinen Titel, die ein Browser beim
   Drucken ergänzt, und es hängt nicht von Druckeinstellungen ab. Die Bilder werden
   für den Bericht als JPEG auf höchstens 1600 px bzw. 400 dpi der gedruckten Größe
   verkleinert (Qualität 85, bei Bedarf abgesenkt, insgesamt rund 7 MB Bildbudget,
   Metadaten wie GPS entfallen); die Originale im Speicher bleiben unverändert.
   18 Fotos ergeben etwa 4–5 MB (selbst 18 extrem verrauschte Fotos bleiben bei rund
   6,5 MB). Jede Seite trägt „Vertraulich – enthält Originalfotos“; abrufbar nur mit
   Admin-Session oder API-Token und erst nach Quizende, `Cache-Control: no-store`.
   Eine HTML-Fassung desselben Inhalts liefert `GET …/report` (Vorschau mit Links
   zum PDF und zum HTML-Download, ohne Skript).

Die Personenliste ist in jeder Runde gleich und alphabetisch sortiert. Personen,
Bilder, Zuordnungen und Sticker werden beim Start eingefroren; so kann die Liste
keine Hinweise liefern und eine laufende Runde nicht nachträglich verändert
werden. Neue Mitspielende geben auf der Startseite die Quiz-ID ein, danach PIN
und Namen; **„Beitreten“** meldet sie an und bringt sie in die **Lobby** mit
Bildanzahl, Personenanzahl, aktueller Teilnehmerzahl und
Wertungsregeln. Erst der Moderator gibt das erste Bild frei; alle berechtigten
Teilnehmer erhalten es synchron per SSE. Wer während einer freigegebenen
Bildrunde neu beitritt, wartet bis zur nächsten Runde oder einer ausdrücklich
neu gestarteten Bildrunde. Das betrifft auch direkte Bildabrufe und eigene
Antwort-Requests: Die Sperre wird auf dem Server durchgesetzt.
Ein Reload stellt dieselbe Teilnahme wieder her, der Knopf „Quiz-Übersicht“
führt jederzeit zurück. Verpasste Runden zählen null.
„Schließen“ verhindert neue Beitritte, entfernt aber keine laufenden Spieler.

Admin-Anmeldung und Spielteilnahme sind getrennt: Wer als Admin selbst spielen
will, muss wie alle anderen mit Quiz-ID, PIN und Spielernamen beitreten. Der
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
Zeiten werden nur mit einer Nachkommastelle angezeigt (`74,7 s` bzw. `74.7 s`);
Speicherung, Rangberechnung und API bleiben millisekundengenau. Die Plätze 1–3
tragen lokale Gold-/Silber-/Bronze-Medaillen (SVG) auf dem Podest und in der
Ergebnistabelle, bei Gleichstand für alle Geteilten.

### Quiz-ID, Direktlink und QR-Code

Jedes Quiz hat neben seiner langen internen ID (192 Bit, nur für die API und
interne URLs) eine **kurze Quiz-ID** aus sechs zufälligen Zeichen, angezeigt als
`ABC-DEF`. Das Alphabet (`23456789ABCDEFGHJKMNPQRSTVWXYZ`) enthält keine
verwechselbaren Zeichen (kein 0/O, 1/I/L, U); bei der Eingabe zählen weder
Groß-/Kleinschreibung noch Bindestrich oder Leerzeichen. Die ID ist zufällig,
nie fortlaufend und ändert sich nicht. Beim ersten Start dieser Version erhalten
**bestehende Quiz per Datenbank-Migration** automatisch eine eindeutige ID
(Schema-Version 3; die Spalte `quiz.short_id` ist eindeutig indiziert).

Der **Direktlink** `https://<host>/q/<ID>` öffnet die Startseite mit
vorausgefüllter ID; PIN und Name müssen trotzdem eingegeben werden. Die PIN steht
nie in einer URL, auch nicht im QR-Code: Er kodiert genau diesen Direktlink. Die
Seite fragt die Datenbank nicht ab und sieht für bestehende und unbekannte IDs
identisch aus. QR-Codes werden ausschließlich lokal erzeugt, ohne
Teilnehmer-Tokens oder Spielernamen. Beides, Link und QR-Code, ist ohne PIN
wertlos; die PIN muss getrennt (z. B. im selben Teams-Chat) weitergegeben werden.
Einladungscodes, die die PIN umgehen, gibt es nicht mehr; alte Links mit
`#invite=…` oder `#pin=…` werden ignoriert. In Produktion muss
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
| Personen | `GET …/persons` (je Person `image_count`/`has_image`), `POST …/persons` und `POST …/persons/bulk` (reine Antwortoptionen), `GET/PUT/DELETE …/persons/{person}` |
| Bilder | `GET/POST …/images` (Upload multipart mit `person_id` **oder** `person_name`), `GET/PUT/DELETE …/images/{image}`, `PUT …/images/order`; jedes Bild enthält `stickers` und die Anzahl `sticker_count` |
| Bildreihenfolge | `PUT …/content/order` (gleichbedeutend mit `PUT …/images/order`; vollständige Liste der Bild-IDs, IDs von Personen ohne Bild werden ignoriert), `POST …/content/shuffle` (mischt nur Bilder, mindestens zwei) |
| Gesamtübersicht | `GET /api/v1/stats` (Anzahl Quizze nach Stand, Personen, Bilder, Teilnehmer, Runden, Tipps sowie Speicher für Bilddateien, Datenbank und gesamt; auch als Kachel oben in der Quiz-Verwaltung) |
| Teilen | `GET …/share` (Direktlink, Quiz-ID, PIN und fertiger Teilen-Text als `text`/`html`), `GET …/qr` (PNG des Direktlinks ohne PIN) |
| Geschützte Admin-Bilder | `GET …/images/{image}/original` (ohne Sticker), `GET …/images/{image}/thumbnail` (Vorschau **mit** Stickern) |
| Sticker | `GET/POST/PUT …/images/{image}/stickers`, `GET/PUT/DELETE …/stickers/{sticker}` |
| Moderation | `POST …/control/{start\|next\|advance\|back\|reveal\|skip\|stop\|restart\|reset\|reveal-result}` (`advance` = „Nächstes Bild“: offene Runde überspringen, im Rückblick vorwärts, sonst `next`; `back` = vorheriges Bild im Rückblick, `view_round` im Quiz-JSON) |
| Ergebnisse/Teilnahme | `GET …/results`, `GET …/results/{participant}`, `GET …/report.pdf` (Abschlussbericht als kompaktes A4-PDF mit Seitenzahlen, nur nach Quizende), `GET …/report` (dasselbe als HTML mit eingebetteten Originalbildern, `?download=1` als Datei), `GET …/participants`, `DELETE …/participants/{participant}` |

Personen und Bilder sind unabhängig: Eine Person kann nur Antwortoption sein
(ohne Bild) oder ein oder mehrere Bilder haben.

```sh
API=http://127.0.0.1:8100/api/v1; AUTH="Authorization: Bearer $QUIZ_API_TOKEN"

# Person mit Bild: vorhandener Name (ohne Beachtung der Großschreibung) wird verwendet, sonst neu angelegt.
curl -H "$AUTH" -F person_name="Alice Example" -F text="Ein altes Foto" -F file=@alice.jpg $API/quizzes/$QUIZ/images
# → Quiz-JSON plus "image_id", "person_id", "person_created": true|false

# Bild für eine vorhandene Person (wie bisher)
curl -H "$AUTH" -F person_id=$PERSON -F file=@zweites.jpg $API/quizzes/$QUIZ/images

# Reine Antwortoptionen; bulk ist idempotent
curl -H "$AUTH" -H 'Content-Type: application/json' -d '{"names":["Bert Example","alice example"]}' \
  $API/quizzes/$QUIZ/persons/bulk
# → Quiz-JSON plus "created": [{…}], "skipped": ["alice example"]

# Wer ist nur Antwortoption?
curl -H "$AUTH" $API/quizzes/$QUIZ/persons | jq '.[] | select(.has_image|not) | .name'

# Bild löschen: Person bleibt Antwortoption. Person mit Bildern löschen nur mit Bestätigung (sonst 409).
curl -X DELETE -H "$AUTH" $API/quizzes/$QUIZ/images/$IMAGE
curl -X DELETE -H "$AUTH" "$API/quizzes/$QUIZ/persons/$PERSON?with_images=1"
```

**Während eines laufenden Quiz** sind nur Hinzufügen erlaubt (Umbenennen, Löschen,
Sortieren und Sticker bleiben auf die Lobby beschränkt). Neue Bilder und Antwortoptionen
gelten ab der nächsten Runde. In der Lobby und nach dem Auflösen oder Überspringen einer
Runde geht beides; während einer offenen Runde nur ein Bild für eine bereits vorhandene
Person, denn eine neue Antwortoption würde die laufende Runde verändern (sonst `409`).
Nach Quizende ist nichts mehr hinzufügbar (`409`).

`content_order` enthält ausschließlich Bild-IDs in Spielreihenfolge; Personen ohne
Bild sind reine Antwortoptionen (`persons`). Beim Start bereinigt eine Migration
alte Quizze (Personen-IDs fallen heraus, die Reihenfolge der Bilder bleibt).
`PUT` auf Metadaten enthält Person-ID und Text; Quiz-Metadaten erlauben einzelne
Felder `title`, `open` (Beitritt geöffnet), `pin` (genau vier Ziffern) und
`bonus_seconds` (1–600). Jede Quiz-Antwort enthält zusätzlich die kurze `short_id`
(Format `ABC-DEF`); sie ist nicht änderbar.
Neue Quiz erhalten ohne PIN-Angabe eine zufällige PIN. Löschen eines Quiz erfordert
`?confirm=<quiz-id>`.
Stickerkoordinaten `x/y` sind relative Mittelpunkte (0–1), `size` ist der Durchmesser
relativ zur kürzeren Bildkante (0,03–1); maximal 32 Sticker.

In der Verwaltung zeigt jedes Bild ein Badge mit Icon („3 Sticker“ bzw. „Keine
Abdeckung“, Warnfarbe) und eine Vorschau mit eingerechneten Stickern. Über der Liste
steht „2 von 7 Bildern ohne Abdeckung“, ein Filter zeigt nur Bilder ohne Abdeckung.
Startet der Moderator ein Quiz mit unabgedeckten Bildern, fragt die Moderation
„N Bilder ohne Abdeckung – trotzdem starten?“. Dafür liefert der Moderations-Status
in der Lobby `uncovered_images`; die API `control/start` selbst bleibt unverändert und
startet weiterhin ohne Rückfrage.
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
# Nach Quizende: Abschlussbericht (PDF mit Originalbildern, vertraulich) als Datei laden:
curl --fail-with-body -o bericht.pdf "$QUIZ_BASE_URL/api/v1/quizzes/$QUIZ_ID/report.pdf" \
  -H "Authorization: Bearer $QUIZ_API_TOKEN"
```

Browser-Teilnahme beginnt mit `POST /public/join` und dem Body
`{"id":"ABC-DEF","pin":"0123","name":"…"}`. **Quiz-ID und PIN sind immer
erforderlich**; die lange interne ID wird dort nicht akzeptiert. Die Antwort
`{"saved":true,"quiz":"<interne ID>"}` setzt das Teilnehmer-Cookie. Danach nutzt
der Browser die Cookie-geschützten Endpunkte unter `/public/quizzes/{quiz}`
(interne ID): `GET /state`, `GET /events` (SSE) und `POST /answers` mit
`round_id` und opakem `choice`. Diese Endpunkte haben weder Admin-CRUD noch
Steuerung. Öffentliche Antwort auf jeden gültigen Tipp ist bytegleich
`{"saved":true}` plus Zeilenumbruch, unabhängig von seiner Richtigkeit.
Es gibt **keine** öffentliche Quiz-Liste (`GET /public/quizzes` → 404).
`GET /public/quizzes/{quiz}` (lösungsfreie Quiz-Übersicht mit `short_id` und
`join_url`), `GET …/qr` (PNG) und `GET …/share` (Teilen-Text ohne PIN) sind nur
für bereits Beigetretene und Admins erreichbar; alle anderen erhalten dasselbe
404 wie für ein unbekanntes Quiz. Der Beitritt prüft ID und PIN gemeinsam und
zählt nur Fehlversuche (siehe „Rate-Limits“). Beitritt ist nur bei
geöffnetem Quiz möglich; ein bereits Beigetretener kommt mit ID und PIN auch bei
geschlossenem Quiz wieder hinein. Moderations-Zustand und -SSE liegen
separat unter `/moderate/{quiz}/state` bzw. `/events` und benötigen eine
Admin-Session; Admin-Cookies allein ersetzen keine Teilnehmer-Anmeldung.
Eine PIN-Änderung beendet bestehende Teilnahmen nicht; diese können vom Admin
gezielt entfernt werden. Sie ändert auch keine bereits geteilten Links, denn
diese enthalten die PIN nicht.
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
persons:          # optional: weitere Namen, die nur Antwortoption sind
  - Bert Example
extra_names:      # gleichbedeutend mit persons, gedacht für reine Antwortnamen
  - Carla Example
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
`quizctl` gibt nach dem Import neben dem Verwaltungslink die **Quiz-ID**, die
**PIN** und den Direktlink aus (`Quiz-ID: ABC-DEF`, `PIN: 0123`,
`Link: …/q/ABC-DEF`).
Bildpersonen werden automatisch zur Personenliste ergänzt (Namen werden ohne
Beachtung der Großschreibung zusammengeführt); `persons` und `extra_names` legen
reine Antwortoptionen ohne Bild an. Import prüft Manifest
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
Im Rückblick („Zurück“) zeigen alle Bildschirme nur frühere, bereits aufgelöste Runden;
übersprungene Runden bleiben ohne Bild und Lösung, künftige Runden sind nie erreichbar.
Der Abschlussbericht enthält die **unverdeckten Originalfotos** und ist deshalb nur mit
Admin-Session oder API-Token und erst nach Quizende abrufbar, `Cache-Control: no-store`,
(HTML zusätzlich mit eigener Content-Security-Policy ohne externe Ressourcen) und dem
Hinweis „Vertraulich – enthält Originalfotos“ auf jeder Seite. Den heruntergeladenen
Bericht wie die Originale behandeln und nach dem Einsatz löschen.

**Vor dem Upload Einwilligung aller abgebildeten Personen einholen.** Bilder,
Begleittexte und Namen nur für dieses Quiz verwenden und danach das Quiz löschen.
Dies entfernt Bilder, Personen, Teilnehmer und Antworten samt Zuordnungen.
Eine bereits heruntergeladene Kopie und externe Backups lassen sich dadurch nicht
zurückrufen; auch Sicherungen gemäß vereinbarter Aufbewahrung löschen.
Keine Analyse-/Trackingdienste, kein externer Bilddienst. Cloudflare terminiert
jedoch TLS und verarbeitet als vorgeschalteter Anbieter Verbindungsdaten.
Quiz-ID und Direktlink sind kein Identitätsnachweis: Wer ID und PIN kennt,
kann mit einem freien Namen beitreten. Die vierstellige PIN ist eine Schranke mit
Rate-Limits, kein Ersatz für einen starken Login; ID und PIN deshalb nur im
vorgesehenen Team verteilen. Ohne Quiz-Liste und ohne PIN-umgehende Links
verrät die App Fremden nichts über vorhandene Quiz.
Vorhandene Quiz erhalten beim ersten Start dieser Version automatisch eine
zufällige PIN und behalten ihre bisherige Bonuszeit von 60 Sekunden. Die PIN
steht anschließend in den Admin-Einstellungen. Zusätzlich bekommt jedes
Quiz seine kurze Quiz-ID (siehe oben); frühere Links der Form `/play/<lange ID>`
und Einladungscodes funktionieren zum Beitreten nicht mehr, der Direktlink
`/q/<Quiz-ID>` ersetzt sie. Bilder, Teilnahmen und bisherige Ergebnisse bleiben erhalten.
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
Das PDF bettet die Schriften „Go Regular“ und „Go Bold“ ein (© 2016 Bigelow & Holmes Inc., BSD-3-Clause-artige Go-Fonts-Lizenz, Teil von `golang.org/x/image`).