package api

import (
	"encoding/json"
	"net/http"
	"os"
	"time"
)

// Submission хранит данные сдачи
type Submission struct {
	ID          string    `json:"id"`
	Student     string    `json:"student"`
	Assignment  string    `json:"assignment"`
	Filename    string    `json:"filename"`
	SubmittedAt time.Time `json:"submitted_at"`
}

// Report соединяет результат проверки со сдачей
type Report struct {
	Submission
	Success bool   `json:"success"`
	Status  string `json:"status"`
	Details string `json:"details"`
}

// JSON отправляет ответ с нужным HTTP-статусом
func JSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

// возвращает ошибку в том же формате что и все ответы
func Error(w http.ResponseWriter, status int, message string) {
	JSON(w, status, map[string]string{"error": message})
}

// Env берёт настройку из окружения или использует значение для запуска
func Env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// проверяет ключ перед обращением к файлу
func ValidID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
