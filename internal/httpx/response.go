// Package httpx 是统一响应信封与业务错误的定义处。
//
// 成功：{code:200,message:"success",data:…,errorCode:null,timestamp}
// 失败：{code:<HTTP 状态>,message:"中文提示",data:null,errorCode:"MACHINE_CODE",timestamp}
// 导出接口返回文件流，不套信封。
package httpx

import (
	"encoding/json"
	"log"
	"net/http"
	"reflect"
	"time"
)

type Envelope struct {
	Code      int     `json:"code"`
	Message   string  `json:"message"`
	Data      any     `json:"data"`
	ErrorCode *string `json:"errorCode"`
	Timestamp string  `json:"timestamp"`
}

func OK(w http.ResponseWriter, data any) {
	write(w, http.StatusOK, success(data))
}

// Created 对应 HTTP 201；信封 code 与旧实现一致，固定为 200。
func Created(w http.ResponseWriter, data any) {
	write(w, http.StatusCreated, success(data))
}

func success(data any) Envelope {
	return Envelope{
		Code:      200,
		Message:   "success",
		Data:      data,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
}

func Fail(w http.ResponseWriter, status int, errorCode, message string) {
	code := errorCode
	write(w, status, Envelope{
		Code:      status,
		Message:   message,
		ErrorCode: &code,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	})
}

// WriteError 把错误统一成信封；非 *Error 一律 500，对外不泄露内部细节。
func WriteError(w http.ResponseWriter, err error) {
	if e, ok := err.(*Error); ok {
		Fail(w, e.Status, e.Code, e.Message)
		return
	}
	log.Printf("未处理错误: %s", reflect.TypeOf(err))
	Fail(w, http.StatusInternalServerError, "INTERNAL_ERROR", "服务器内部错误")
}

func write(w http.ResponseWriter, status int, env Envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(env)
}
