package order

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

const MaxSize = 256 * 1024

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

func ValidID(id string) bool { return idPattern.MatchString(id) }

func Validate(data []byte) (string, error) {
	if len(data) > MaxSize {
		return "", errors.New("order exceeds 256 KiB")
	}
	var fields map[string]json.RawMessage
	if !utf8.Valid(data) || json.Unmarshal(data, &fields) != nil || fields == nil {
		return "", errors.New("expected a UTF-8 JSON object")
	}
	var id string
	if json.Unmarshal(fields["order_uid"], &id) != nil || !ValidID(id) {
		return "", errors.New("invalid order_uid")
	}
	var delivery struct {
		Name    string `json:"name"`
		Phone   string `json:"phone"`
		Zip     string `json:"zip"`
		City    string `json:"city"`
		Address string `json:"address"`
		Region  string `json:"region"`
		Email   string `json:"email"`
	}
	if json.Unmarshal(fields["delivery"], &delivery) != nil || strings.TrimSpace(delivery.Name) == "" {
		return "", errors.New("invalid delivery: name is required")
	}
	var payment struct {
		Transaction  string `json:"transaction"`
		RequestID    string `json:"request_id"`
		Currency     string `json:"currency"`
		Provider     string `json:"provider"`
		Amount       *int64 `json:"amount"`
		PaymentDT    int64  `json:"payment_dt"`
		Bank         string `json:"bank"`
		DeliveryCost int64  `json:"delivery_cost"`
		GoodsTotal   int64  `json:"goods_total"`
		CustomFee    int64  `json:"custom_fee"`
	}
	if json.Unmarshal(fields["payment"], &payment) != nil || strings.TrimSpace(payment.Transaction) == "" || payment.Amount == nil || *payment.Amount < 0 {
		return "", errors.New("invalid payment: transaction and non-negative integer amount are required")
	}
	var items []struct {
		ChrtID      int64  `json:"chrt_id"`
		TrackNumber string `json:"track_number"`
		Price       int64  `json:"price"`
		RID         string `json:"rid"`
		Name        string `json:"name"`
		Sale        int64  `json:"sale"`
		Size        string `json:"size"`
		TotalPrice  int64  `json:"total_price"`
		NmID        int64  `json:"nm_id"`
		Brand       string `json:"brand"`
		Status      int64  `json:"status"`
	}
	if json.Unmarshal(fields["items"], &items) != nil || len(items) == 0 {
		return "", errors.New("items must be a non-empty array of objects")
	}
	for _, item := range items {
		if strings.TrimSpace(item.Name) == "" {
			return "", errors.New("each item must have a name")
		}
	}
	return id, nil
}
