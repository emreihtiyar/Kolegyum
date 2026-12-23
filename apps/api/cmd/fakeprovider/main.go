// Sahte model sağlayıcısı: gerçek token harcamadan uygulamayı denemek için. "make fake" çalıştırır.
package main

import (
	"log"
	"net/http"
	"time"

	"kolegyum/internal/fake"
)

func main() {
	log.Println("sahte sağlayıcı hazır: http://localhost:8082/v1 (token gerekmez)")
	log.Fatal(http.ListenAndServe("127.0.0.1:8082", fake.Handler("", 1500*time.Millisecond)))
}
