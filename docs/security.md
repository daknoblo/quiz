# Schutz vor Schummeln und Datenschutz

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

## Upgrade von Vorabversionen

Vorhandene Quiz erhalten beim ersten Start dieser Version automatisch eine
zufällige PIN und behalten ihre bisherige Bonuszeit von 60 Sekunden. Die PIN
steht anschließend in den Admin-Einstellungen. Zusätzlich bekommt jedes
Quiz seine kurze Quiz-ID (siehe oben); frühere Links der Form `/play/<lange ID>`
und Einladungscodes funktionieren zum Beitreten nicht mehr, der Direktlink
`/q/<Quiz-ID>` ersetzt sie. Bilder, Teilnahmen und bisherige Ergebnisse bleiben erhalten.
Vor dem Upgrade eine Sicherung anlegen. Ältere Images kennen die neuen Einstellungen
nicht; ein Rollback sollte deshalb zusammen mit der passenden Datensicherung erfolgen.
