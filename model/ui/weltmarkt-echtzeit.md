# Weltmarkt-Simulation mit interaktiver Oberfläche

## Ursprünglicher Vorschlag

Die Profit-Triplet-Demo soll zu einer zeitabhängigen Simulation mit einer
Qt-Oberfläche und einem REST-Service erweitert werden:

- Es gibt `N` Anbieter mit jeweils getrenntem Kundenstamm sowie einen
  gemeinsamen Weltmarkt.
- Gleichzeitig bietet jeder Verkäufer `n` ein Modell `m` an. Mit der
  Wahrscheinlichkeit `w` wird dasselbe Modell auch auf dem Markt eines
  anderen Verkäufers angeboten.
- Auf dem Markt eines Verkäufers `v` wird `m` anhand der gesamten
  Gewinnspanne des besten Profit-Triplets bewertet, das `m` enthält. Diese
  Bewertung wird als `m.v.b` bezeichnet.
- Kunden können ein Modell nur auf dem Weltmarkt kaufen. Der Weltmarktpreis
  wird als Durchschnitt der Gewinnspannen berechnet, einschließlich der
  Bewertungen `m.v.b` aller beteiligten Direktverkäufer.
- Bevor ein Modell auf dem Weltmarkt angeboten wird, vergeht für jeden
  Direktverkäufer eine zufällige Dauer, um seine marktbezogene Gewinnspanne
  zu ermitteln.

Jeder Verkäufer erhält ein eigenes `PriceSpanSet`; ein weiteres gehört zum
Weltmarkt. Marktereignisse sollen automatisch erzeugt werden, auch um
steigende Eingabemengen darstellen zu können.

Mehrere gleichzeitige Echtzeitansichten können unterschiedliche interaktive
Eigenschaften anbieten. Beispielsweise soll ein Mausklick auf ein Modell
das jeweils entscheidende Profit-Triplet in allen beteiligten Märkten
einschließlich des Weltmarkts hervorheben.

## Bewertung und Empfehlungen

Die Idee verbindet den bestehenden Algorithmus mit einem anschaulichen,
zeitabhängigen System. Für ATCSim und ähnliche Stellen wäre besonders
interessant, was die Umsetzung über C++, Qt, Nebenläufigkeit,
Zustandsverwaltung und interaktive Darstellung zeigt. Die Marktregeln
selbst stehen dabei weniger im Vordergrund.

Überzeugend wären insbesondere unabhängig fortschreitende Märkte,
verzögerte Auswirkungen auf den Weltmarkt und eine Oberfläche, die während
der Verarbeitung bedienbar bleibt. Die Hervorhebung der Triplets würde
sichtbar machen, welche Daten zu einer Bewertung geführt haben. Ein fester
Zufalls-Seed könnte Simulationsläufe reproduzierbar und testbar machen.

Vor der Umsetzung sollten insbesondere folgende Fragen geklärt werden:

1. **Preis und Gewinnspanne:** Soll der Weltmarktpreis tatsächlich der
   Durchschnitt der Gewinnspannen sein oder ein Grundpreis zuzüglich einer
   daraus berechneten Spanne? Das sind wirtschaftlich unterschiedliche
   Größen.
2. **Fehlendes Triplet:** Was geschieht, wenn für ein Modell auf einem
   Markt noch kein gültiges Profit-Triplet existiert? Die Oberfläche könnte
   zunächst „noch nicht verfügbar“ anzeigen.
3. **Zeitliche Konsistenz:** Die beim Anklicken hervorgehobenen Triplets
   sollen zu den angezeigten Bewertungen passen. Bei laufender Simulation
   benötigt die Ansicht dafür einen erkennbaren Zustand beziehungsweise
   Zeitpunkt.
4. **Verzögerte Angebote:** Es ist festzulegen, wann ein Weltmarktangebot
   entsteht und welche Bewertungen einfließen, wenn die beteiligten
   Direktverkäufer nach unterschiedlichen Verzögerungen bereit sind.

Jedes `PriceSpanSet` sollte seine Eingaben weiterhin nacheinander
verarbeiten. Verschiedene Märkte können parallel arbeiten; daraus ergibt
sich aber nicht automatisch eine weltweite Reihenfolge aller Ereignisse.

Für einen überschaubaren ersten Ausbau empfiehlt sich folgende Reihenfolge:

1. Zwei oder drei simulierte Verkäufer und einen Weltmarkt mit automatisch
   erzeugten Ereignissen.
2. Eine einfache Qt-Ansicht des aktuellen Zustands und der Ereignisliste.
3. Die marktübergreifende Hervorhebung der zu einem ausgewählten Modell
   gehörenden Triplets.
4. Erst danach steigende Last und zusätzliche Visualisierungen.

Für die Vorstellung des Projekts ist „interaktive, zeitabhängige
Simulation“ zunächst die präzisere Bezeichnung. „Echtzeit“ kann garantierte
Antwortzeiten bedeuten; solche Garantien sollten nur behauptet werden, wenn
sie ausdrücklich festgelegt und nachgewiesen sind. Schon ein kleiner
funktionierender Ausschnitt oder ein klar erklärtes Konzept kann für ein
Gespräch wertvoller sein als eine umfangreiche, instabile Umsetzung.
