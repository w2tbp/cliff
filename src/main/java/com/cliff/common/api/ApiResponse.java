package com.cliff.common.api;

public record ApiResponse<T>(int code, String message, T data, String errorCode, long timestamp) {
    public static <T> ApiResponse<T> ok(T data) {
        return new ApiResponse<>(200, "success", data, null, System.currentTimeMillis());
    }

    public static ApiResponse<Void> error(int code, String message, String errorCode) {
        return new ApiResponse<>(code, message, null, errorCode, System.currentTimeMillis());
    }
}
