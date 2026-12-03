package httpx

import (
	"encoding/json"
	"errors"
	"net/http"
)

// DecodeJSON 解析请求体：拒绝未知字段；超限与格式错误统一转成业务错误。
func DecodeJSON(r *http.Request, target any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			return New(http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "请求内容过大")
		}
		return BadRequest("INVALID_INPUT", "请求格式不正确")
	}
	return nil
}
