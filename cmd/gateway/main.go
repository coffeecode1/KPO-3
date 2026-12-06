package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"html/template"
	"io"
	"log"
	"net/http"
	"net/url"
	"time"

	"KPO-3/internal/api"
)

var store = api.Env("STORE_URL", "http://localhost:8081")
var analyze = api.Env("ANALYZE_URL", "http://localhost:8082")
var client = &http.Client{Timeout: 20 * time.Second}

//go:embed report.html
var page string
var card = template.Must(template.New("report").Parse(page))

// main открывает загрузку сдачи и отчёты
func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /submissions", submit)
	mux.HandleFunc("GET /reports/{id}", report)
	mux.HandleFunc("GET /reports/{id}/view", report)
	mux.HandleFunc("GET /assignments/{assignment}/reports", summary)
	log.Fatal(http.ListenAndServe(api.Env("ADDR", ":8080"), mux))
}

// call передаёт запрос сервису и дает ошибку если не получилось
func call(w http.ResponseWriter, r *http.Request, service, method, address, contentType string, body io.Reader) (*http.Response, bool) {
	req, err := http.NewRequestWithContext(r.Context(), method, address, body)
	if err != nil {
		api.Error(w, 500, "Неверный адрес "+service)
		return nil, false
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := client.Do(req)
	if err != nil {
		api.Error(w, 503, service+" недоступен")
		return nil, false
	}
	return resp, true
}

// forward сохраняет ответ внутреннего сервиса
func forward(w http.ResponseWriter, resp *http.Response) {
	w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}

// submit сначала сохраняет форму в Store, а потом передаёт данные сдачи в Analyze
func submit(w http.ResponseWriter, r *http.Request) {
	saved, ok := call(w, r, "Store", "POST", store+"/artifacts", r.Header.Get("Content-Type"), r.Body)
	if !ok {
		return
	}
	defer saved.Body.Close()
	if saved.StatusCode != 201 {
		forward(w, saved)
		return
	}
	var sub api.Submission
	if err := json.NewDecoder(saved.Body).Decode(&sub); err != nil || !api.ValidID(sub.ID) {
		api.Error(w, 502, "Неправильный ответ Store")
		return
	}
	w.Header().Set("X-Submission-ID", sub.ID)
	data, err := json.Marshal(sub)
	if err != nil {
		api.Error(w, 500, "Не получилось передать данные сдачи")
		return
	}
	result, ok := call(w, r, "Analyze", "POST", analyze+"/reports", "application/json", bytes.NewReader(data))
	if !ok {
		return
	}
	defer result.Body.Close()
	forward(w, result)
}

// report - возвращает отчёт в JSON или показывает его как страницу
func report(w http.ResponseWriter, r *http.Request) {
	resp, ok := call(w, r, "Analyze", "GET", analyze+"/reports/"+url.PathEscape(r.PathValue("id")), "", nil)
	if !ok {
		return
	}
	defer resp.Body.Close()
	if r.Pattern != "GET /reports/{id}/view" || resp.StatusCode != 200 {
		forward(w, resp)
		return
	}
	var result api.Report
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		api.Error(w, 502, "Некорректный отчёт Analyze")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	card.Execute(w, result)
}

// результаты по выбранному заданию
func summary(w http.ResponseWriter, r *http.Request) {
	resp, ok := call(w, r, "Analyze", "GET", analyze+"/assignments/"+url.PathEscape(r.PathValue("assignment"))+"/reports", "", nil)
	if !ok {
		return
	}
	defer resp.Body.Close()
	forward(w, resp)
}
