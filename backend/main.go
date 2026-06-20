package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const listenAddr = "127.0.0.1:8333"
const defaultCurrency = "CNY"
const exchangeRateSource = "中国人民银行基准汇率"

type CurrencyInfo struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Symbol string `json:"symbol"`
}

var supportedCurrencies = []CurrencyInfo{
	{Code: "CNY", Name: "人民币", Symbol: "¥"},
	{Code: "USD", Name: "美元", Symbol: "$"},
	{Code: "EUR", Name: "欧元", Symbol: "€"},
	{Code: "GBP", Name: "英镑", Symbol: "£"},
	{Code: "JPY", Name: "日元", Symbol: "¥"},
	{Code: "HKD", Name: "港币", Symbol: "HK$"},
	{Code: "SGD", Name: "新加坡元", Symbol: "S$"},
	{Code: "AUD", Name: "澳元", Symbol: "A$"},
	{Code: "CAD", Name: "加元", Symbol: "C$"},
}

var mockExchangeRates = map[string]map[string]float64{
	"2026-06-18": {"USD": 7.2580, "EUR": 7.8652, "GBP": 9.1234, "JPY": 0.0485, "HKD": 0.9285, "SGD": 5.3821, "AUD": 4.7234, "CAD": 5.3456},
	"2026-06-19": {"USD": 7.2612, "EUR": 7.8723, "GBP": 9.1345, "JPY": 0.0487, "HKD": 0.9289, "SGD": 5.3856, "AUD": 4.7267, "CAD": 5.3489},
	"2026-06-20": {"USD": 7.2645, "EUR": 7.8789, "GBP": 9.1456, "JPY": 0.0489, "HKD": 0.9293, "SGD": 5.3892, "AUD": 4.7301, "CAD": 5.3523},
	"2026-06-21": {"USD": 7.2678, "EUR": 7.8856, "GBP": 9.1567, "JPY": 0.0491, "HKD": 0.9297, "SGD": 5.3928, "AUD": 4.7335, "CAD": 5.3557},
	"2026-06-22": {"USD": 7.2712, "EUR": 7.8923, "GBP": 9.1678, "JPY": 0.0493, "HKD": 0.9301, "SGD": 5.3964, "AUD": 4.7369, "CAD": 5.3591},
	"2026-06-23": {"USD": 7.2745, "EUR": 7.8989, "GBP": 9.1789, "JPY": 0.0495, "HKD": 0.9305, "SGD": 5.4000, "AUD": 4.7403, "CAD": 5.3625},
	"2026-06-24": {"USD": 7.2778, "EUR": 7.9056, "GBP": 9.1900, "JPY": 0.0497, "HKD": 0.9309, "SGD": 5.4036, "AUD": 4.7437, "CAD": 5.3659},
	"2026-06-25": {"USD": 7.2812, "EUR": 7.9123, "GBP": 9.2011, "JPY": 0.0499, "HKD": 0.9313, "SGD": 5.4072, "AUD": 4.7471, "CAD": 5.3693},
}

type PurchaseRequest struct {
	ID           string `json:"id"`
	ItemName     string `json:"itemName"`
	Quantity     int    `json:"quantity"`
	Unit         string `json:"unit"`
	BudgetCents  int    `json:"budgetCents"`
	RequiredDate string `json:"requiredDate"`
	Requester    string `json:"requester"`
	Note         string `json:"note"`
	Status       string `json:"status"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

type SupplierQuote struct {
	ID                     string  `json:"id"`
	RequestID              string  `json:"requestId"`
	SupplierName           string  `json:"supplierName"`
	Currency               string  `json:"currency"`
	OriginalUnitPriceCents int     `json:"originalUnitPriceCents"`
	OriginalFreightCents   int     `json:"originalFreightCents"`
	ExchangeRate           float64 `json:"exchangeRate"`
	ExchangeRateSource     string  `json:"exchangeRateSource"`
	ExchangeRateDate       string  `json:"exchangeRateDate"`
	UnitPriceCents         int     `json:"unitPriceCents"`
	FreightCents           int     `json:"freightCents"`
	LeadDays               int     `json:"leadDays"`
	PaymentTerms           string  `json:"paymentTerms"`
	ValidUntil             string  `json:"validUntil"`
	Remark                 string  `json:"remark"`
	CreatedAt              string  `json:"createdAt"`
	TotalCents             int     `json:"totalCents"`
	OriginalTotalCents     int     `json:"originalTotalCents"`
	IsRecommended          bool    `json:"isRecommended"`
}

type PurchaseOrder struct {
	ID                   string  `json:"id"`
	OrderNo              string  `json:"orderNo"`
	RequestID            string  `json:"requestId"`
	QuoteID              string  `json:"quoteId"`
	SupplierName         string  `json:"supplierName"`
	Currency             string  `json:"currency"`
	OriginalTotalCents   int     `json:"originalTotalCents"`
	ExchangeRate         float64 `json:"exchangeRate"`
	ExchangeRateSource   string  `json:"exchangeRateSource"`
	ExchangeRateDate     string  `json:"exchangeRateDate"`
	TotalCents           int     `json:"totalCents"`
	ExpectedDeliveryDate string  `json:"expectedDeliveryDate"`
	Status               string  `json:"status"`
	CreatedAt            string  `json:"createdAt"`
}

type StoreData struct {
	Requests []PurchaseRequest `json:"requests"`
	Quotes   []SupplierQuote   `json:"quotes"`
	Orders   []PurchaseOrder   `json:"orders"`
}

type App struct {
	mu       sync.Mutex
	dataPath string
	data     StoreData
}

func main() {
	app, err := NewApp(filepath.Join("data", "store.json"))
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/overview", app.handleOverview)
	mux.HandleFunc("/api/requests", app.handleRequests)
	mux.HandleFunc("/api/requests/", app.handleRequestActions)
	mux.HandleFunc("/api/currencies", handleCurrencies)
	mux.HandleFunc("/api/exchange-rate", handleExchangeRate)
	mux.Handle("/", http.FileServer(http.Dir(filepath.Join("..", "frontend"))))

	log.Printf("procurement quote service listening on http://%s", listenAddr)
	if err := http.ListenAndServe(listenAddr, withCORS(mux)); err != nil {
		log.Fatal(err)
	}
}

func handleCurrencies(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, supportedCurrencies)
}

func handleExchangeRate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	currency := r.URL.Query().Get("currency")
	date := r.URL.Query().Get("date")
	if strings.TrimSpace(currency) == "" {
		writeError(w, http.StatusBadRequest, "currency is required")
		return
	}
	currency = strings.ToUpper(currency)
	if currency == "CNY" {
		writeJSON(w, http.StatusOK, map[string]any{
			"currency": "CNY",
			"rate":     1.0,
			"source":   exchangeRateSource,
			"date":     time.Now().UTC().Format("2006-01-02"),
		})
		return
	}
	if strings.TrimSpace(date) == "" {
		date = time.Now().UTC().Format("2006-01-02")
	}
	rate, err := getExchangeRate(currency, date)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"currency": currency,
		"rate":     rate,
		"source":   exchangeRateSource,
		"date":     date,
	})
}

func getExchangeRate(currency, date string) (float64, error) {
	if rates, ok := mockExchangeRates[date]; ok {
		if rate, ok := rates[currency]; ok {
			return rate, nil
		}
	}
	return 0, fmt.Errorf("exchange rate not available for %s on %s", currency, date)
}

func isCurrencySupported(currency string) bool {
	for _, c := range supportedCurrencies {
		if c.Code == currency {
			return true
		}
	}
	return false
}

func convertToCNY(amountCents int, rate float64) int {
	return int(math.Round(float64(amountCents) * rate))
}

func NewApp(dataPath string) (*App, error) {
	app := &App{dataPath: dataPath}
	if err := os.MkdirAll(filepath.Dir(dataPath), 0755); err != nil {
		return nil, err
	}
	if err := app.load(); err != nil {
		return nil, err
	}
	return app, nil
}

func (a *App) load() error {
	raw, err := os.ReadFile(a.dataPath)
	if errors.Is(err, os.ErrNotExist) {
		a.data = seedData()
		return a.saveLocked()
	}
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		a.data = seedData()
		return a.saveLocked()
	}
	return json.Unmarshal(raw, &a.data)
}

func (a *App) saveLocked() error {
	raw, err := json.MarshalIndent(a.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := a.dataPath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, a.dataPath)
}

func (a *App) handleOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	writeJSON(w, http.StatusOK, a.snapshotLocked())
}

func (a *App) handleRequests(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.mu.Lock()
		defer a.mu.Unlock()
		writeJSON(w, http.StatusOK, a.snapshotLocked())
	case http.MethodPost:
		var input PurchaseRequest
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid json body")
			return
		}
		if err := validateRequest(input); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		now := time.Now().UTC().Format(time.RFC3339)
		input.ID = "req-" + randomID()
		input.Status = "quoting"
		input.CreatedAt = now
		input.UpdatedAt = now

		a.mu.Lock()
		a.data.Requests = append(a.data.Requests, input)
		err := a.saveLocked()
		result := a.snapshotLocked()
		a.mu.Unlock()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to persist request")
			return
		}
		writeJSON(w, http.StatusCreated, result)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *App) handleRequestActions(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/requests/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) != 2 {
		writeError(w, http.StatusNotFound, "route not found")
		return
	}
	requestID, action := parts[0], parts[1]
	switch action {
	case "quotes":
		a.createQuote(w, r, requestID)
	case "orders":
		a.createOrder(w, r, requestID)
	default:
		writeError(w, http.StatusNotFound, "route not found")
	}
}

func (a *App) createQuote(w http.ResponseWriter, r *http.Request, requestID string) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var input SupplierQuote
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}

	if strings.TrimSpace(input.Currency) == "" {
		input.Currency = defaultCurrency
	}

	if err := validateQuote(input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	today := time.Now().UTC()
	todayStr := today.Format("2006-01-02")

	if input.Currency != "CNY" {
		rateDate := todayStr
		if strings.TrimSpace(input.ExchangeRateDate) != "" {
			parsedDate, err := time.Parse("2006-01-02", strings.TrimSpace(input.ExchangeRateDate))
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid exchangeRateDate format, expected YYYY-MM-DD")
				return
			}
			earliest := today.AddDate(0, 0, -30)
			if parsedDate.After(today) {
				writeError(w, http.StatusBadRequest, "exchangeRateDate cannot be in the future")
				return
			}
			if parsedDate.Before(earliest) {
				writeError(w, http.StatusBadRequest, "exchangeRateDate cannot be earlier than 30 days ago")
				return
			}
			rateDate = parsedDate.Format("2006-01-02")
		}

		rate, err := getExchangeRate(input.Currency, rateDate)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("汇率数据缺失：%s（%s）暂无可用汇率，请更换报价日期或联系管理员。原始错误：%s", input.Currency, rateDate, err.Error()))
			return
		}

		input.ExchangeRateDate = rateDate
		input.ExchangeRateSource = exchangeRateSource
		input.ExchangeRate = rate
		input.UnitPriceCents = convertToCNY(input.OriginalUnitPriceCents, rate)
		input.FreightCents = convertToCNY(input.OriginalFreightCents, rate)
	} else {
		input.ExchangeRate = 1.0
		input.ExchangeRateSource = exchangeRateSource
		input.ExchangeRateDate = todayStr
		input.UnitPriceCents = input.OriginalUnitPriceCents
		input.FreightCents = input.OriginalFreightCents
	}

	now := time.Now().UTC().Format(time.RFC3339)
	input.ID = "quote-" + randomID()
	input.RequestID = requestID
	input.CreatedAt = now

	a.mu.Lock()
	if a.findRequestLocked(requestID) == nil {
		a.mu.Unlock()
		writeError(w, http.StatusNotFound, "request not found")
		return
	}
	a.data.Quotes = append(a.data.Quotes, input)
	err := a.saveLocked()
	result := a.snapshotLocked()
	a.mu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to persist quote")
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (a *App) createOrder(w http.ResponseWriter, r *http.Request, requestID string) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var input struct {
		QuoteID string `json:"quoteId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if strings.TrimSpace(input.QuoteID) == "" {
		writeError(w, http.StatusBadRequest, "quoteId is required")
		return
	}

	a.mu.Lock()
	req := a.findRequestLocked(requestID)
	quote := a.findQuoteLocked(input.QuoteID)
	if req == nil {
		a.mu.Unlock()
		writeError(w, http.StatusNotFound, "request not found")
		return
	}
	if quote == nil || quote.RequestID != requestID {
		a.mu.Unlock()
		writeError(w, http.StatusNotFound, "quote not found for request")
		return
	}
	if existing := a.findOrderByRequestLocked(requestID); existing != nil {
		result := a.snapshotLocked()
		a.mu.Unlock()
		writeJSON(w, http.StatusOK, result)
		return
	}

	currency := quote.Currency
	if currency == "" {
		currency = "CNY"
	}

	var orderRate float64 = 1.0
	var orderRateSource string = exchangeRateSource
	var orderRateDate string = quote.ExchangeRateDate
	var orderTotal int
	var orderOriginalTotal int = quote.OriginalUnitPriceCents*req.Quantity + quote.OriginalFreightCents

	if currency != "CNY" {
		rateDate := strings.TrimSpace(quote.ExchangeRateDate)
		if rateDate == "" {
			a.mu.Unlock()
			writeError(w, http.StatusBadRequest, "报价缺少汇率日期，无法生成订单")
			return
		}
		serverRate, rateErr := getExchangeRate(currency, rateDate)
		if rateErr != nil {
			a.mu.Unlock()
			writeError(w, http.StatusBadRequest, fmt.Sprintf("汇率校验失败：%s（%s）暂无可用汇率，无法生成订单。请稍后重试或联系管理员。原始错误：%s", currency, rateDate, rateErr.Error()))
			return
		}
		orderRate = serverRate
		orderRateSource = exchangeRateSource
		orderRateDate = rateDate

		originalUnitTotal := quote.OriginalUnitPriceCents * req.Quantity
		orderTotal = convertToCNY(originalUnitTotal, serverRate) + convertToCNY(quote.OriginalFreightCents, serverRate)
	} else {
		orderRate = 1.0
		orderRateSource = exchangeRateSource
		orderRateDate = quote.ExchangeRateDate
		if orderRateDate == "" {
			orderRateDate = time.Now().UTC().Format("2006-01-02")
		}
		orderTotal = quote.UnitPriceCents*req.Quantity + quote.FreightCents
	}

	now := time.Now().UTC()
	order := PurchaseOrder{
		ID:                   "po-" + randomID(),
		OrderNo:              fmt.Sprintf("PO-%s-%03d", now.Format("20060102"), len(a.data.Orders)+1),
		RequestID:            requestID,
		QuoteID:              quote.ID,
		SupplierName:         quote.SupplierName,
		Currency:             currency,
		OriginalTotalCents:   orderOriginalTotal,
		ExchangeRate:         orderRate,
		ExchangeRateSource:   orderRateSource,
		ExchangeRateDate:     orderRateDate,
		TotalCents:           orderTotal,
		ExpectedDeliveryDate: now.AddDate(0, 0, quote.LeadDays).Format("2006-01-02"),
		Status:               "created",
		CreatedAt:            now.Format(time.RFC3339),
	}
	a.data.Orders = append(a.data.Orders, order)
	for i := range a.data.Requests {
		if a.data.Requests[i].ID == requestID {
			a.data.Requests[i].Status = "ordered"
			a.data.Requests[i].UpdatedAt = now.Format(time.RFC3339)
			break
		}
	}
	err := a.saveLocked()
	result := a.snapshotLocked()
	a.mu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to persist order")
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (a *App) snapshotLocked() StoreData {
	result := StoreData{
		Requests: append([]PurchaseRequest(nil), a.data.Requests...),
		Quotes:   append([]SupplierQuote(nil), a.data.Quotes...),
		Orders:   append([]PurchaseOrder(nil), a.data.Orders...),
	}
	sort.Slice(result.Requests, func(i, j int) bool {
		return result.Requests[i].CreatedAt > result.Requests[j].CreatedAt
	})

	bestByRequest := map[string]string{}
	bestTotal := map[string]int{}
	quantityByRequest := map[string]int{}
	for _, req := range a.data.Requests {
		quantityByRequest[req.ID] = req.Quantity
	}
	for _, quote := range result.Quotes {
		quantity := quantityByRequest[quote.RequestID]
		total := quote.UnitPriceCents*quantity + quote.FreightCents
		if _, ok := bestTotal[quote.RequestID]; !ok || total < bestTotal[quote.RequestID] {
			bestTotal[quote.RequestID] = total
			bestByRequest[quote.RequestID] = quote.ID
		}
	}
	for i := range result.Quotes {
		quantity := quantityByRequest[result.Quotes[i].RequestID]
		result.Quotes[i].TotalCents = result.Quotes[i].UnitPriceCents*quantity + result.Quotes[i].FreightCents
		result.Quotes[i].OriginalTotalCents = result.Quotes[i].OriginalUnitPriceCents*quantity + result.Quotes[i].OriginalFreightCents
		result.Quotes[i].IsRecommended = bestByRequest[result.Quotes[i].RequestID] == result.Quotes[i].ID
		if result.Quotes[i].Currency == "" {
			result.Quotes[i].Currency = "CNY"
			result.Quotes[i].OriginalUnitPriceCents = result.Quotes[i].UnitPriceCents
			result.Quotes[i].OriginalFreightCents = result.Quotes[i].FreightCents
			result.Quotes[i].ExchangeRate = 1.0
			result.Quotes[i].ExchangeRateSource = exchangeRateSource
			result.Quotes[i].ExchangeRateDate = result.Quotes[i].CreatedAt[:10]
		}
	}
	sort.Slice(result.Quotes, func(i, j int) bool {
		if result.Quotes[i].RequestID == result.Quotes[j].RequestID {
			return result.Quotes[i].TotalCents < result.Quotes[j].TotalCents
		}
		return result.Quotes[i].CreatedAt > result.Quotes[j].CreatedAt
	})
	sort.Slice(result.Orders, func(i, j int) bool {
		return result.Orders[i].CreatedAt > result.Orders[j].CreatedAt
	})
	return result
}

func (a *App) findRequestLocked(id string) *PurchaseRequest {
	for i := range a.data.Requests {
		if a.data.Requests[i].ID == id {
			return &a.data.Requests[i]
		}
	}
	return nil
}

func (a *App) findQuoteLocked(id string) *SupplierQuote {
	for i := range a.data.Quotes {
		if a.data.Quotes[i].ID == id {
			return &a.data.Quotes[i]
		}
	}
	return nil
}

func (a *App) findOrderByRequestLocked(requestID string) *PurchaseOrder {
	for i := range a.data.Orders {
		if a.data.Orders[i].RequestID == requestID {
			return &a.data.Orders[i]
		}
	}
	return nil
}

func validateRequest(req PurchaseRequest) error {
	if strings.TrimSpace(req.ItemName) == "" {
		return errors.New("itemName is required")
	}
	if req.Quantity <= 0 {
		return errors.New("quantity must be greater than 0")
	}
	if strings.TrimSpace(req.Unit) == "" {
		return errors.New("unit is required")
	}
	if req.BudgetCents < 0 {
		return errors.New("budgetCents must be non-negative")
	}
	if strings.TrimSpace(req.RequiredDate) == "" {
		return errors.New("requiredDate is required")
	}
	if strings.TrimSpace(req.Requester) == "" {
		return errors.New("requester is required")
	}
	return nil
}

func validateQuote(quote SupplierQuote) error {
	if strings.TrimSpace(quote.SupplierName) == "" {
		return errors.New("supplierName is required")
	}
	if strings.TrimSpace(quote.Currency) == "" {
		quote.Currency = defaultCurrency
	}
	if !isCurrencySupported(quote.Currency) {
		return fmt.Errorf("unsupported currency: %s", quote.Currency)
	}
	if quote.OriginalUnitPriceCents <= 0 {
		return errors.New("originalUnitPriceCents must be greater than 0")
	}
	if quote.OriginalFreightCents < 0 {
		return errors.New("originalFreightCents must be non-negative")
	}
	if quote.LeadDays <= 0 {
		return errors.New("leadDays must be greater than 0")
	}
	if strings.TrimSpace(quote.PaymentTerms) == "" {
		return errors.New("paymentTerms is required")
	}
	if strings.TrimSpace(quote.ValidUntil) == "" {
		return errors.New("validUntil is required")
	}
	return nil
}

func seedData() StoreData {
	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	usdRate, _ := getExchangeRate("USD", today)
	req := PurchaseRequest{
		ID:           "req-seed-001",
		ItemName:     "Industrial Tablets",
		Quantity:     24,
		Unit:         "pcs",
		BudgetCents:  960000,
		RequiredDate: now.AddDate(0, 0, 25).Format("2006-01-02"),
		Requester:    "Ops Team",
		Note:         "Rugged tablets for warehouse receiving stations.",
		Status:       "quoting",
		CreatedAt:    now.Add(-2 * time.Hour).Format(time.RFC3339),
		UpdatedAt:    now.Add(-2 * time.Hour).Format(time.RFC3339),
	}
	return StoreData{
		Requests: []PurchaseRequest{req},
		Quotes: []SupplierQuote{
			{
				ID:                     "quote-seed-001",
				RequestID:              req.ID,
				SupplierName:           "Northwind Supply",
				Currency:               "CNY",
				OriginalUnitPriceCents: 37200,
				OriginalFreightCents:   3500,
				ExchangeRate:           1.0,
				ExchangeRateSource:     exchangeRateSource,
				ExchangeRateDate:       today,
				UnitPriceCents:         37200,
				FreightCents:           3500,
				LeadDays:               9,
				PaymentTerms:           "Net 30",
				ValidUntil:             now.AddDate(0, 0, 11).Format("2006-01-02"),
				Remark:                 "Includes standard warranty.",
				CreatedAt:              now.Add(-90 * time.Minute).Format(time.RFC3339),
			},
			{
				ID:                     "quote-seed-002",
				RequestID:              req.ID,
				SupplierName:           "Global Tech Imports",
				Currency:               "USD",
				OriginalUnitPriceCents: 50000,
				OriginalFreightCents:   8000,
				ExchangeRate:           usdRate,
				ExchangeRateSource:     exchangeRateSource,
				ExchangeRateDate:       today,
				UnitPriceCents:         convertToCNY(50000, usdRate),
				FreightCents:           convertToCNY(8000, usdRate),
				LeadDays:               14,
				PaymentTerms:           "T/T in advance",
				ValidUntil:             now.AddDate(0, 0, 10).Format("2006-01-02"),
				Remark:                 "Overseas supplier, USD quotation.",
				CreatedAt:              now.Add(-85 * time.Minute).Format(time.RFC3339),
			},
			{
				ID:                     "quote-seed-003",
				RequestID:              req.ID,
				SupplierName:           "Apex Devices",
				Currency:               "CNY",
				OriginalUnitPriceCents: 36500,
				OriginalFreightCents:   5200,
				ExchangeRate:           1.0,
				ExchangeRateSource:     exchangeRateSource,
				ExchangeRateDate:       today,
				UnitPriceCents:         36500,
				FreightCents:           5200,
				LeadDays:               12,
				PaymentTerms:           "50% deposit",
				ValidUntil:             now.AddDate(0, 0, 13).Format("2006-01-02"),
				Remark:                 "Lowest unit price but slower delivery.",
				CreatedAt:              now.Add(-80 * time.Minute).Format(time.RFC3339),
			},
		},
		Orders: []PurchaseOrder{},
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func randomID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b[:])
}
