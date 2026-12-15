# Ein Quiz durchführen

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

## Quiz-ID, Direktlink und QR-Code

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
bleiben bis zur Admin-Auflösung erlaubt. Rangfolge laut Klarstellung des Betreibers:
**Treffer → Gesamtpunkte → geringere Gesamtzeit der Treffer**. Die ursprünglich
notierte Punkte-zuerst-Sortierung hätte mehr Treffer nicht zuverlässig bevorzugt.
Vollständiger Gleichstand teilt sich denselben Rang.
