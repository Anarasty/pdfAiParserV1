package openrouter

import (
	"context"
	"errors"
	"net/http/httptrace"
	"time"
)

// Trace only connection stages and timing; never log headers or document content.
func (c *Client) tracedContext(ctx context.Context, started time.Time) context.Context {
	elapsed := func() time.Duration { return time.Since(started).Round(time.Millisecond) }
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) {
			c.Logger.Printf("OpenRouter: соединение получено; reused=%t; длительность=%s", info.Reused, elapsed())
		},
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err != nil {
				c.Logger.Printf("OpenRouter: ошибка отправки запроса; длительность=%s; ошибка=%v", elapsed(), info.Err)
				return
			}
			c.Logger.Printf("OpenRouter: запрос передан в соединение; ожидаем ответ API; длительность=%s", elapsed())
		},
		GotFirstResponseByte: func() {
			c.Logger.Printf("OpenRouter: получен первый байт ответа; длительность=%s", elapsed())
		},
	})
}

func (c *Client) logRequestError(err error, started time.Time) {
	reason := "ошибка соединения"
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		reason = "истёк лимит ожидания ответа"
	case errors.Is(err, context.Canceled):
		reason = "запрос отменён"
	}
	c.Logger.Printf("OpenRouter: токены недоступны; длительность=%s; %s", time.Since(started).Round(time.Millisecond), reason)
}
