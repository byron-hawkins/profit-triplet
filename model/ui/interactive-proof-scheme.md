# Interaktive Darstellung von Prüfschemata

Ein grafisches Frontend soll die deklarierte Prüfauslegung und ihre
Verbindungen zum Quelltext verständlich und interaktiv darstellen. Eine
Schemaansicht könnte beispielsweise Ziele, Induktionskomponenten,
Transitionen und Subgoals zeigen und das Öffnen der zugehörigen Quellstellen
ermöglichen.

## Bereits vorhandene Daten

Das JSON von `meta lint` enthält unter anderem:

- Ziele, Element-Tags und die Quellpositionen der Annotationen;
- Bedingungen und markierte Induktionsatome;
- Zustandsänderungen mit zugehörigen Transition-Tags;
- Schemaregeln als Text sowie ausgewählte Quelldateien und deren Hashes.

Damit lässt sich grundsätzlich eine anklickbare Übersicht der erfolgreich
geparsten Annotationen erstellen. Die Position bezeichnet derzeit die
Annotation, nicht jede einzelne Regel oder Bedingung darin.

## Fehlende Bausteine

1. **Aktuelle Grammatik:** `meta lint` unterstützt noch nicht alle neuen
   BNF-Formen, insbesondere `cases[may]`, `cases[must]` und die
   Subgoal-Bindungen `attach`, `taking`, `giving` und `detach`. Die
   vorhandenen Schemata können daher noch nicht vollständig ausgegeben werden.
2. **Strukturierte Schemaregeln:** Die `scheme`-Einträge sind Textzeilen.
   Ein Frontend könnte sie selbst parsen; ein strukturierter Baum für
   `base`, `step`, `sequence`, `cases` und Transitionen würde diese Arbeit
   jedoch vermeiden.
3. **Aufgelöste Beziehungen:** Tags sind vorhanden, aber ihre Verbindungen
   zwischen Schemakomponenten, Quellstellen und Subgoals liegen noch nicht als
   aufgelöster Graph vor.
4. **Kontrollfluss und Prüfstatus:** Das Lint-JSON enthält weder den
   Kontrollfluss des Go-Programms noch Ergebnisse einer Schemavalidierung
   oder eines Beweises. Dafür sind zusätzliche Daten späterer
   Analyseschritte erforderlich.

`meta lint` schreibt JSON nur bei erfolgreicher Prüfung. Bei einem Fehler
kann eine ältere Ausgabedatei bestehen bleiben; ihr Vorhandensein allein
zeigt daher keinen erfolgreichen aktuellen Lauf an.

## Mögliche Umsetzung

1. `meta lint` an die aktuelle
   [BNF](../meta/symbolic-abstraction.bnf) anpassen und die
   Schemaregeln strukturiert ausgeben. Darauf aufbauend kann eine erste
   interaktive Ansicht das deklarierte Schema darstellen.
2. Ein späteres `meta scheme` kann die Referenzen auflösen und ein eigenes,
   quellverknüpftes Diagrammmodell bereitstellen. Siehe den
   [Entwurf für `meta scheme`](../meta/meta-scheme-design.md).
3. Kontrollfluss und Ergebnisse weiterer Analysen bei Bedarf ergänzen. Ein
   unvollständiges Ergebnis muss als solches erkennbar bleiben.

Die Oberfläche soll deutlich zwischen **deklariert**, **strukturell geprüft**
und **bewiesen** unterscheiden. Eine Darstellung der Annotationen allein ist
kein Nachweis ihrer Korrektheit.
