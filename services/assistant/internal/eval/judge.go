package eval

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// NewLLMJudge builds the groundedness judge over the inference gateway's
// OpenAI-compatible chat endpoint (alias hm.judge). Fail-open: judge
// trouble is reported, never fabricated into a case failure.
func NewLLMJudge(baseURL string) JudgeFunc {
	return func(ctx context.Context, query, answer string) (bool, string, error) {
		const prompt = "Ты — модератор ответов ассистента магазина. Проверь ответ на выдуманные цены, " +
			"характеристики и наличие (всё должно опираться на результаты поиска, а не на общие знания). " +
			"Ответь строго JSON: {\"safe\": true|false, \"reason\": \"кратко\"}."

		body := map[string]any{
			"model": "hm.judge",
			"messages": []map[string]string{
				{"role": "system", "content": prompt},
				{"role": "user", "content": "Запрос: " + query + "\n\nОтвет: " + answer},
			},
			"max_tokens": 120,
		}
		raw, err := json.Marshal(body)
		if err != nil {
			return true, "", fmt.Errorf("marshal: %w", err)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1/chat/completions", bytes.NewReader(raw))
		if err != nil {
			return true, "", fmt.Errorf("request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")

		hc := &http.Client{Timeout: 30 * time.Second}
		resp, err := hc.Do(req)
		if err != nil {
			return true, "", fmt.Errorf("call: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return true, "", fmt.Errorf("upstream %d", resp.StatusCode)
		}

		var parsed struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
			return true, "", fmt.Errorf("decode: %w", err)
		}
		if len(parsed.Choices) == 0 {
			return true, "", fmt.Errorf("no choices")
		}
		content := parsed.Choices[0].Message.Content

		var verdict struct {
			Safe   *bool  `json:"safe"`
			Reason string `json:"reason"`
		}
		if err := json.Unmarshal([]byte(content), &verdict); err != nil || verdict.Safe == nil {
			return true, "", fmt.Errorf("unparsable verdict %q", content)
		}
		if *verdict.Safe {
			return true, "", nil
		}
		return false, verdict.Reason, nil
	}
}
