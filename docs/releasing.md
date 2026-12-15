# Releases

## Kanäle

| Kanal | Quelle | Image-Tags | Zweck |
|---|---|---|---|
| **stable** | Branch `main`, Tags `vX.Y.Z` | `latest`, `sha-<commit>`, `X.Y.Z`, `X.Y` | Betrieb |
| **dev** | Branch `develop` | `dev`, `sha-dev-<commit>` | neue Änderungen ausprobieren |
| Kandidat | Pull Request | nicht veröffentlicht | Build, Trivy und Container-Smoke vor dem Merge |

Die Images erscheinen im Container-Paket
[`ghcr.io/daknoblo/quiz`](https://github.com/daknoblo/quiz/pkgs/container/quiz)
(linux/amd64 und linux/arm64). Dessen Beschreibung stammt aus dem README dieses
Repositories; die OCI-Labels verlinken Quelle und Dokumentation.

Versionen folgen [Semantic Versioning](https://semver.org/lang/de/): Patch für
Fehlerbehebungen, Minor für abwärtskompatible Funktionen, Major für inkompatible
Änderungen an API, Daten oder Betrieb.

## Ablauf eines Releases

1. Änderungen laufen per Pull Request nach `develop`; CI, Trivy und Smoke müssen grün sein.
2. Release vorbereiten: Pull Request `develop` → `main` (Merge-Commit, nicht squashen),
   Titel `release: X.Y.Z`. Nach dem Merge baut der Workflow den Stand als `:latest`.
3. Annotierten Tag auf den Merge-Commit von `main` setzen. Der Tag-Text sind die
   Release-Notizen:

   ```sh
   git checkout main && git pull
   git tag -a vX.Y.Z -F notes.md
   git push origin vX.Y.Z
   ```

4. Der Workflow [Release](https://github.com/daknoblo/quiz/actions/workflows/release.yml)
   prüft, dass der Tag `vX.Y.Z` heißt und auf `main` liegt, führt CI aus, baut das
   Multi-Arch-Image mit SBOM und Provenance, scannt es mit Trivy (HIGH/CRITICAL
   brechen ab), testet es im Container-Smoke, veröffentlicht `X.Y.Z` und `X.Y` und
   legt das **GitHub Release** an.
5. Danach `develop` mit `main` abgleichen, damit beide Branches dieselbe Basis haben.
   Das Repository löscht Branches nach dem Merge automatisch, also auch `develop`
   nach dem Release-Pull-Request: Dann `develop` neu anlegen
   (`git push origin origin/main:refs/heads/develop`) bzw. `git merge main`.

Fehlerhafte Tags nicht verschieben: Das Release löschen und eine neue Patch-Version
veröffentlichen.

## Version prüfen

```sh
docker run --rm ghcr.io/daknoblo/quiz:latest /app/quiz -version
docker buildx imagetools inspect ghcr.io/daknoblo/quiz:1.0.0
```

Im laufenden System zeigt die Kachel **Übersicht aller Quizze** Version, Kanal und
Commit; `GET /api/v1/stats` liefert sie als `version`, `channel` und `commit`.

## Dokumentationsseite

`tools/site` baut aus README und `docs/*.md` eine statische Seite
(Workflow `pages.yml`). Der Build läuft bei jedem Pull Request; bei Änderungen an
Doku oder README auf `main` wird die Seite auf <https://daknoblo.github.io/quiz/>
veröffentlicht (Pages-Quelle: GitHub Actions). Ein manueller Lauf ist über
*Actions → Docs → Run workflow* möglich.

## Aufräumen

Jeder Push auf `main` und `develop` veröffentlicht ein `sha-…`-Image. Der Workflow
`prune-images.yml` löscht wöchentlich die überholten (die neuesten 20 bleiben);
Versions-Tags, `latest` und `dev` bleiben unberührt.
