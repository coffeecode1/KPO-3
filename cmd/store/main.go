package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"KPO-3/internal/api"
)

var dir = api.Env("DATA_DIR", "data/store")

// main поднимает сервис где хранятся файлы
func main() {
	if err := os.MkdirAll(dir, 0755); err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /artifacts", save)
	mux.HandleFunc("GET /artifacts/{id}", download)
	log.Fatal(http.ListenAndServe(api.Env("ADDR", ":8081"), mux))
}

// save принимает файл и записывает рядом инфу о загрузке
func save(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<20)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			api.Error(w, 413, "Запрос превышает 16 МБ")
			return
		}
		api.Error(w, 400, "Нужна форма multipart/form-data")
		return
	}
	defer r.MultipartForm.RemoveAll()
	student := strings.TrimSpace(r.PostFormValue("student"))
	assignment := strings.TrimSpace(r.PostFormValue("assignment"))
	file, header, err := r.FormFile("file")
	if err != nil {
		api.Error(w, 400, "Нужно приложить file")
		return
	}
	defer file.Close()
	if student == "" || assignment == "" {
		api.Error(w, 400, "Нужно заполнить student и assignment")
		return
	}
	var key [16]byte
	if _, err := rand.Read(key[:]); err != nil {
		api.Error(w, 500, "Не удалось создать ID")
		return
	}
	sub := api.Submission{
		ID:          hex.EncodeToString(key[:]),
		Student:     student,
		Assignment:  assignment,
		Filename:    header.Filename,
		SubmittedAt: time.Now().UTC(),
	}
	if err := writeArtifact(sub, file); err != nil {
		api.Error(w, 500, "Не удалось сохранить сдачу")
		return
	}
	api.JSON(w, 201, sub)
}

// writeArtifact показывает каталог только после записи и файла
func writeArtifact(sub api.Submission, src io.Reader) error {
	tmp, err := os.MkdirTemp(dir, "upload-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	dst, err := os.Create(filepath.Join(tmp, "source"))
	if err != nil {
		return err
	}
	_, writeErr := io.Copy(dst, src)
	if err := dst.Close(); err != nil {
		return err
	}
	if writeErr != nil {
		return writeErr
	}
	data, err := json.Marshal(sub)
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(tmp, "submission.json"), data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, sub.ID))
}

// download отдаёт сохранённые байты по ID, имя из формы не участвует в пути
func download(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !api.ValidID(id) {
		api.Error(w, 404, "Файл не найден")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeFile(w, r, filepath.Join(dir, id, "source"))
}
