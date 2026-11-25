package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// TODO: обработчики create/get/cancel и health/ready.

func homeHandler(w http.ResponseWriter, r *http.Request) {

}

func createHandler(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Ошибка чтения тела", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	w.WriteHeader(http.StatusCreated)
	fmt.Print(body)
}

func getHandler(w http.ResponseWriter, r *http.Request) {

}

func cancelHandler(w http.ResponseWriter, r *http.Request) {

}

func healthHandler(w http.ResponseWriter, r *http.Request) {

}

func readyHandler(w http.ResponseWriter, r *http.Request) {

}

func writeJobResponse(w http.ResponseWriter, resp JobResponse) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}
