package llm

import (
	"encoding/json"
	"errors"
	"strings"
)

// ParseJSON model cevabının içindeki ilk JSON nesnesini okur; kod bloğu ve açıklama metnini atlar.
func ParseJSON(text string, out any) error {
	var last error = errors.New("cevapta JSON nesnesi yok")
	for i := 0; i < len(text); {
		start := strings.IndexByte(text[i:], '{')
		if start < 0 {
			break
		}
		i += start
		if err := json.NewDecoder(strings.NewReader(text[i:])).Decode(out); err == nil {
			return nil
		} else {
			last = err
		}
		i++
	}
	return last
}
