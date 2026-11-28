package main

import (
	"crypto/rand"
	"encoding/hex"
	"flag"
	"log"
	"os"
	"time"

	"github.com/nats-io/stan.go"
	"kt4/orders/internal/config"
)

func main() {
	path := flag.String("file", "model.json", "file to publish verbatim (invalid payloads are allowed for testing)")
	flag.Parse()
	payload, err := os.ReadFile(*path)
	if err != nil {
		log.Fatal(err)
	}
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		log.Fatal(err)
	}
	broker, err := stan.Connect(config.Cluster(), "kt4-pub-"+hex.EncodeToString(suffix[:]),
		stan.NatsURL(config.BrokerURL()), stan.PubAckWait(5*time.Second))
	if err != nil {
		log.Fatal(err)
	}
	err = broker.Publish(config.Subject(), payload)
	_ = broker.Close()
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("NATS Streaming confirmed publication: %s (%d bytes)", config.Subject(), len(payload))
}
