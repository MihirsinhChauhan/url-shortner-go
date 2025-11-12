package main


import (
	"fmt"
	"net/http"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
)


func generateCode() string {
	b := make([]byte, 6)
	rand.Read(b)
	return base64.URLEncoding.EncodeToString(b)[:8]
}

func shortenHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}

	var input struct{ URL string `json:"url"` }
	json.NewDecoder(r.Body).Decode(&input)

	short := generateCode()
	resp := map[string]string{"short": "http://localhost:8080/" + short}
	json.NewEncoder(w).Encode(resp)
}

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "Hello, Go!")
	})

	http.HandleFunc("/shorten", shortenHandler)
	
	fmt.Println("Server on :8080")
	http.ListenAndServe(":8080", nil)
}