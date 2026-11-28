package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/stan.go"
	"kt4/orders/internal/config"
	"kt4/orders/internal/order"
)

//go:embed index.html
var index string

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	startup, finish := context.WithTimeout(ctx, 30*time.Second)
	defer finish()
	db, err := pgxpool.New(startup, config.Get("DATABASE_URL", "postgres://orders_app:kt4_app_local@127.0.0.1:5434/orders?sslmode=disable"))
	if err != nil {
		return fmt.Errorf("PostgreSQL config: %w", err)
	}
	defer db.Close()
	store, err := order.Load(startup, db)
	if err != nil {
		return fmt.Errorf("load cache from PostgreSQL: %w", err)
	}
	log.Printf("cache restored: %d orders", store.Size())

	lost := make(chan error, 1)
	clientID := config.Get("STAN_CLIENT_ID", "kt4-orders-service")
	broker, err := stan.Connect(config.Cluster(), clientID, stan.NatsURL(config.BrokerURL()),
		stan.Pings(5, 3), stan.SetConnectionLostHandler(func(_ stan.Conn, err error) {
			select {
			case lost <- fmt.Errorf("NATS Streaming connection lost: %w", err):
			default:
			}
		}))
	if err != nil {
		return fmt.Errorf("connect to NATS Streaming: %w", err)
	}
	defer broker.Close()
	sub, err := broker.Subscribe(config.Subject(), func(msg *stan.Msg) { consume(ctx, store, msg) },
		stan.DurableName(config.Get("STAN_DURABLE", "kt4-orders-durable")),
		stan.DeliverAllAvailable(), stan.SetManualAckMode(), stan.AckWait(co10*time.Send), stan.MaxInflight(1))
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	defer sub.Close() // Unsubscribe would delete the durable state.
	finish()

	srv := &http.Server{
		Addr: config.Get("HTTP_ADDR", "127.0.0.1:8084"), Handler: handler(store),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: time.Minute,
	}
	listener, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return fmt.Errorf("HTTP listen: %w", err)
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(listener) }()
	log.Printf("subscribed to %s; HTTP at http://%s", config.Subject(), listener.Addr())

	select {
	case <-ctx.Done():
	case err = <-lost:
	case err = <-served:
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
	}
	cancel()
	shutdown, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()
	if shutdownErr := srv.Shutdown(shutdown); shutdownErr != nil {
		_ = srv.Close()
		if err == nil {
			err = shutdownErr
		}
	}
	return err
}

func consume(parent context.Context, store *order.Store, msg *stan.Msg) {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()

	id, validation := order.Validate(msg.Data)
	var reason string
	if validation != nil {
		reason = validation.Error()
	} else {
		conflict, err := store.Put(ctx, id, msg.Data)
		switch {
		case order.InvalidForJSONB(err):
			reason = "JSON cannot be represented as PostgreSQL jsonb"
		case err != nil:
			log.Printf("seq=%d: database write/read failed; no ACK (error type: %T)", msg.Sequence, err)
			return
		case conflict:
			reason = "order_uid already exists with different data"
		}
	}
	if reason != "" {
		if err := store.Reject(ctx, msg.Subject, msg.Sequence, msg.Data, reason); err != nil {
			log.Printf("seq=%d: could not record rejection; no ACK (error type: %T)", msg.Sequence, err)
			return
		}
		log.Printf("seq=%d rejected: %s", msg.Sequence, reason)
	} else {
		log.Printf("seq=%d saved: %s", msg.Sequence, id)
	}
	if err := msg.Ack(); err != nil {
		log.Printf("seq=%d ACK failed: %v", msg.Sequence, err)
	}
}

type orderReader interface {
	Get(id string) (string, bool)
}

func handler(store orderReader) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, index)
	})
	mux.HandleFunc("GET /api/orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		id := r.PathValue("id")
		if !order.ValidID(id) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"Некорректный ID заказа"}`)
			return
		}
		payload, ok := store.Get(id)
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":"Заказ не найден"}`)
			return
		}
		_, _ = io.WriteString(w, payload)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}
