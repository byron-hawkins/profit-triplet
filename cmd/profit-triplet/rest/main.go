package main

func main() {
  /* @-main#FreshQueue:
   *   (=)role: &queue becomes singular
   *   (=)role: queue.set is idle
   */
  queue := NewQueue() /* @= read */
  queue.start()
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

*/
