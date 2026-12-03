package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"cliff/internal/httpx"
)

const (
	MaxOutputTokens  = 16384
	maxResponseBytes = 16 << 20
	networkAttempts  = 3
)

type Client struct {
	guard *EndpointGuard
	http  *http.Client
}

type Reply struct {
	Content      string
	InputTokens  int
	OutputTokens int
	ElapsedMS    int64
	RawBody      string
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model          string          `json:"model"`
	Messages       []chatMessage   `json:"messages"`
	MaxTokens      int             `json:"max_tokens"`
	Temperature    float64         `json:"temperature"`
	Stream         bool            `json:"stream"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
}

type responseFormat struct {
	Type string `json:"type"`
}

func newClient(guard *EndpointGuard) *Client {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 120 * time.Second,
	}
	return &Client{
		guard: guard,
		http: &http.Client{
			Timeout:   120 * time.Second,
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (c *Client) Chat(ctx context.Context, endpoint Endpoint, apiKey, system, user string,
	maxTokens int, jsonOutput bool) (Reply, error) {
	base, err := c.guard.Validate(ctx, endpoint.BaseURL)
	if err != nil {
		return Reply{}, err
	}
	if maxTokens <= 0 {
		maxTokens = MaxOutputTokens
	}
	payload := chatRequest{
		Model: endpoint.Model,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
		MaxTokens:   maxTokens,
		Temperature: 0.3,
		Stream:      false,
	}
	if jsonOutput {
		payload.ResponseFormat = &responseFormat{Type: "json_object"}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Reply{}, httpx.New(http.StatusInternalServerError, "INTERNAL_ERROR", "请求构造失败")
	}
	requestURL := strings.TrimRight(base.String(), "/") + "/chat/completions"

	started := time.Now()
	response, err := c.send(ctx, requestURL, apiKey, body)
	if err != nil {
		return Reply{}, err
	}
	defer response.Body.Close()
	elapsed := time.Since(started).Milliseconds()

	status := response.StatusCode
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return Reply{}, httpx.New(http.StatusBadGateway, "MODEL_AUTH", "模型 Key 无效或无权限，请检查模型设置")
	case status == http.StatusTooManyRequests:
		return Reply{}, httpx.New(http.StatusBadGateway, "MODEL_RATE_LIMIT", "模型服务限流，请稍后重试")
	case status == http.StatusPaymentRequired:
		return Reply{}, httpx.New(http.StatusBadGateway, "MODEL_QUOTA", "模型账户余额不足，请充值后重试")
	case status != http.StatusOK:
		return Reply{}, httpx.New(http.StatusBadGateway, "MODEL_UNAVAILABLE",
			"模型服务返回异常（HTTP "+strconv.Itoa(status)+"）")
	}

	raw, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return Reply{}, httpx.New(http.StatusBadGateway, "MODEL_UNAVAILABLE", "模型服务连接失败，请稍后重试")
	}
	if len(raw) > maxResponseBytes {
		return Reply{}, httpx.New(http.StatusBadGateway, "MODEL_PARSE", "模型响应过大")
	}
	var decoded struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return Reply{}, httpx.New(http.StatusBadGateway, "MODEL_PARSE", "模型响应不是有效 JSON")
	}
	if len(decoded.Choices) == 0 || strings.TrimSpace(decoded.Choices[0].Message.Content) == "" {
		if len(decoded.Choices) > 0 && decoded.Choices[0].FinishReason == "length" {
			return Reply{}, httpx.New(http.StatusBadGateway, "MODEL_PARSE", "模型输出预算耗尽（推理过长），请重试")
		}
		return Reply{}, httpx.New(http.StatusBadGateway, "MODEL_PARSE", "模型响应缺少内容")
	}
	return Reply{
		Content:      decoded.Choices[0].Message.Content,
		InputTokens:  decoded.Usage.PromptTokens,
		OutputTokens: decoded.Usage.CompletionTokens,
		ElapsedMS:    elapsed,
		RawBody:      string(raw),
	}, nil
}

func (c *Client) send(ctx context.Context, requestURL, apiKey string, body []byte) (*http.Response, error) {
	var lastErr error
	for attempt := 1; attempt <= networkAttempts; attempt++ {
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, requestURL, bytes.NewReader(body))
		if err != nil {
			return nil, httpx.New(http.StatusInternalServerError, "INTERNAL_ERROR", "请求构造失败")
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+apiKey)
		response, err := c.http.Do(request)
		if err == nil {
			return response, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
		if attempt < networkAttempts {
			select {
			case <-ctx.Done():
				return nil, httpx.New(http.StatusBadGateway, "MODEL_UNAVAILABLE", "模型调用已中断")
			case <-time.After(time.Duration(attempt) * 200 * time.Millisecond):
			}
		}
	}
	if ctx.Err() != nil {
		return nil, httpx.New(http.StatusBadGateway, "MODEL_UNAVAILABLE", "模型调用已中断")
	}
	if lastErr != nil {
		return nil, httpx.New(http.StatusBadGateway, "MODEL_UNAVAILABLE", "模型服务连接失败，请稍后重试")
	}
	return nil, httpx.New(http.StatusBadGateway, "MODEL_UNAVAILABLE", "模型服务连接失败，请稍后重试")
}
