package config

import "os"

func Get(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func BrokerURL() string { return Get("NATS_URL", "nats://127.0.0.1:4223") }
func Cluster() string   { return Get("STAN_CLUSTER_ID", "orders-cluster") }
func Subject() string   { return Get("STAN_SUBJECT", "orders") }
