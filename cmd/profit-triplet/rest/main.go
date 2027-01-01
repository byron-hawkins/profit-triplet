package main

import (
  "demo/profit-triplet/cmd/profit-triplet/rest/market"
)

func main() {
  /* @-main#FreshQueue:
   *   (=)role: &queue becomes singular
   *   (=)role: queue.set is idle
   */
  queue := market.NewQueue() /* @= read */
  queue.Start()
}

/*
import (
    "crypto/rand"
    "encoding/base64"
    "fmt"
)

func newSessionID() (string, error) {
    bytes := make([]byte, 32)
    if _, err := rand.Read(bytes); err != nil {
        return "", fmt.Errorf("Sitzungs-ID erzeugen: %w", err)
    }
    return base64.RawURLEncoding.EncodeToString(bytes), nil
}

mux.HandleFunc("POST /sessions", createSession)
mux.HandleFunc("POST /points", addPoint)

Entwurf:
• WebSocket oder zweifach HTTP?
• genau wiederholbar oder festgestellte Zufall-Seed unter organische durchführung?
  • Aufnahme-Wiedergabe:
    • steigenden Zähler als Ereignis-ID beideseitig
    • festgestellte Zufall-Seed
    • Ereignisse organisch druchführen
      • erst nach Überprüfung der von Aufnahme bestätigt Reihenfolge von Ereignis-ID
• zentrales Bestandteil mit zusätzlichen Auftragsbearbeitung


*/
