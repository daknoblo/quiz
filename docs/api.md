# REST-API

Vollständiger Vertrag: [`openapi.yaml`](https://github.com/daknoblo/quiz/blob/main/docs/openapi.yaml), Basis `/api/v1`.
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
Die administrative Bearer-API bleibt für den Betreiber vollständig lesbar.

## Ordnerimport mit `quizctl`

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
