package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"KPO-3/internal/api"
)

var dir = api.Env("DATA_DIR", "data/analyze")
var store = api.Env("STORE_URL", "http://localhost:8081")
var client = &http.Client{Timeout: 10 * time.Second}

// main запускает анализ и выдачу сохранённых отчётов
func main() {
	if err := os.MkdirAll(dir, 0755); err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /reports", analyze)
	mux.HandleFunc("GET /reports/{id}", getReport)
	mux.HandleFunc("GET /assignments/{assignment}/reports", summary)
	log.Fatal(http.ListenAndServe(api.Env("ADDR", ":8082"), mux))
}

// analyze читает первый байт файла и EOF у пустого файла означает красный билд
func analyze(w http.ResponseWriter, r *http.Request) {
	var sub api.Submission
	if err := json.NewDecoder(r.Body).Decode(&sub); err != nil || !api.ValidID(sub.ID) {
		api.Error(w, 400, "Неверные данные сдачи")
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), "GET", store+"/artifacts/"+sub.ID, nil)
	if err != nil {
		api.Error(w, 500, "Неверный адрес Store")
		return
	}
	resp, err := client.Do(req)
	if err != nil {
		api.Error(w, 503, "Store недоступен при проверке файла")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		api.Error(w, 502, "Store не выдал файл для анализа")
		return
	}
	var first [1]byte
	_, err = io.ReadFull(resp.Body, first[:])
	if err != nil && !errors.Is(err, io.EOF) {
		api.Error(w, 502, "Не удалось прочитать файл из Store")
		return
	}
	report := api.Report{Submission: sub, Success: err == nil, Status: "failed", Details: "Файл пуст"}
	if report.Success {
		report.Status = "passed"
		report.Details = "Файл содержит данные"
	}
	if err := saveReport(report); err != nil {
		api.Error(w, 500, "Не удалось сохранить отчёт")
		return
	}
	api.JSON(w, 201, report)
}

// saveReport сначала пишет во временный файл, чтобы сводка видела только готовые отчёты
func saveReport(report api.Report) error {
	file, err := os.CreateTemp(dir, "report-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	writeErr := json.NewEncoder(file).Encode(report)
	if err := file.Close(); err != nil {
		return err
	}
	if writeErr != nil {
		return writeErr
	}
	return os.Rename(file.Name(), filepath.Join(dir, report.ID+".json"))
}

// readReport читает один отчёт с диска
func readReport(name string) (api.Report, error) {
	var report api.Report
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err == nil {
		err = json.Unmarshal(data, &report)
	}
	return report, err
}

// getReport ищет результат по номеру сдачи
func getReport(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !api.ValidID(id) {
		api.Error(w, 404, "Отчёт не найден")
		return
	}
	report, err := readReport(id + ".json")
	if errors.Is(err, os.ErrNotExist) {
		api.Error(w, 404, "Отчёт не найден")
		return
	}
	if err != nil {
		api.Error(w, 500, "Не удалось прочитать отчёт")
		return
	}
	api.JSON(w, 200, report)
}

// summary отбирает сдачи по заданию и считает успешные и неуспешные проверки
func summary(w http.ResponseWriter, r *http.Request) {
	assignment := r.PathValue("assignment")
	entries, err := os.ReadDir(dir)
	if err != nil {
		api.Error(w, 500, "Не удалось открыть каталог отчётов")
		return
	}
	reports := []api.Report{}
	passed := 0
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		report, err := readReport(entry.Name())
		if err != nil {
			api.Error(w, 500, "Не удалось прочитать отчёт")
			return
		}
		if report.Assignment == assignment {
			reports = append(reports, report)
			if report.Success {
				passed++
			}
		}
	}
	sort.Slice(reports, func(i, j int) bool { return reports[i].SubmittedAt.Before(reports[j].SubmittedAt) })
	api.JSON(w, 200, map[string]any{"assignment": assignment, "reports": reports, "total": len(reports), "passed": passed, "failed": len(reports) - passed})
}
