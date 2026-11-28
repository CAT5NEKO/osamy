package infrastructure

import (
	"encoding/json"
	"fmt"
	"io"
)

const MaxJSONResponseBodySize = 256 * 1024

func DecodeJSONBody(reader io.Reader, value any) error {
	data, readError := io.ReadAll(io.LimitReader(reader, MaxJSONResponseBodySize+1))
	if readError != nil {
		return readError
	}
	if len(data) > MaxJSONResponseBodySize {
		return fmt.Errorf("json response exceeds %d bytes", MaxJSONResponseBodySize)
	}
	return json.Unmarshal(data, value)
}
