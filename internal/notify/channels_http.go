package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// builder makes the request of one message. It runs at send time, so a secret
// is read only when something is sent.
type builder func(ctx context.Context, m Message) (Request, error)

// httpChannel is a channel whose delivery is one HTTP request.
type httpChannel struct {
	build builder
	tr    Transport
}

// Send builds the request and sends it. A credential that cannot be read is a
// permanent failure of this channel and sends nothing.
func (c httpChannel) Send(ctx context.Context, m Message) Result {
	req, err := c.build(ctx, m)
	if err != nil {
		return Failed(ErrCredential)
	}
	return sendRequest(ctx, c.tr, req)
}

const (
	contentType = "Content-Type"
	jsonType    = "application/json"
	authHeader  = "Authorization"
	bearer      = "Bearer "
)

// jsonBody encodes v without escaping <, > and &, so a golden body reads as the
// service receives it.
func jsonBody(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v) // the values are strings, numbers and maps of them
	return bytes.TrimRight(b.Bytes(), "\n")
}

// clip cuts text to n runes.
func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// clipUTF16 cuts text to n UTF-16 code units without splitting a pair, which
// is how the Telegram Bot API counts the length of a message.
func clipUTF16(s string, n int) string {
	units := 0
	for i, r := range s {
		w := len(utf16.Encode([]rune{r}))
		if units+w > n {
			return s[:i]
		}
		units += w
	}
	return s
}

func newWebhook(spec ChannelSpec, d Deps) Channel {
	limit := d.Cfg.Channels.Webhook.MaxRunes
	return httpChannel{tr: d.Transport, build: func(ctx context.Context, m Message) (Request, error) {
		target, err := d.Secrets.Resolve(ctx, spec.URL)
		if err != nil {
			return Request{}, err
		}
		header := map[string]string{contentType: jsonType}
		if err := addBearer(ctx, d.Secrets, spec.Token, header); err != nil {
			return Request{}, err
		}
		body := jsonBody(map[string]string{
			"kind": m.Kind, "title": m.Title, "detail": m.Detail, "rule": m.Rule, "project": m.Project,
			"time": m.When.Format(time.RFC3339), "text": clip(m.Text(), limit),
		})
		return Request{Method: "POST", URL: target, Header: header, Body: body, AllowHTTP: spec.AllowHTTP}, nil
	}}
}

func newSlack(spec ChannelSpec, d Deps) Channel {
	limit := d.Cfg.Channels.Slack.MaxRunes
	return httpChannel{tr: d.Transport, build: func(ctx context.Context, m Message) (Request, error) {
		target, err := d.Secrets.Resolve(ctx, spec.URL)
		if err != nil {
			return Request{}, err
		}
		text := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(clip(m.Text(), limit))
		return Request{Method: "POST", URL: target, Header: map[string]string{contentType: jsonType}, Body: jsonBody(map[string]string{"text": text})}, nil
	}}
}

func newNtfy(spec ChannelSpec, d Deps) Channel {
	limit := d.Cfg.Channels.Ntfy.MaxRunes
	return httpChannel{tr: d.Transport, build: func(ctx context.Context, m Message) (Request, error) {
		header := map[string]string{contentType: jsonType}
		if err := addBearer(ctx, d.Secrets, spec.Token, header); err != nil {
			return Request{}, err
		}
		prio, ok := d.Cfg.Channels.Ntfy.Priority[m.Kind]
		if !ok {
			prio = d.Cfg.Channels.Ntfy.Priority["default"]
		}
		// The topic travels in the body, not in the address: on a public
		// server it works like a password and must stay out of URLs and logs.
		body := jsonBody(map[string]any{"topic": spec.Topic, "title": m.Title, "message": clip(m.Detail, limit), "priority": prio})
		return Request{Method: "POST", URL: strings.TrimRight(spec.Server, "/"), Header: header, Body: body, AllowHTTP: spec.AllowHTTP}, nil
	}}
}

func newTelegram(spec ChannelSpec, d Deps) Channel {
	limit := d.Cfg.Channels.Telegram.MaxUnits
	return httpChannel{tr: d.Transport, build: func(ctx context.Context, m Message) (Request, error) {
		token, err := d.Secrets.Resolve(ctx, spec.Token)
		if err != nil || token == "" {
			return Request{}, ErrSecretUnavailable
		}
		// No parse mode: the text is plain, so nothing in it can be read as markup.
		body := jsonBody(map[string]any{"chat_id": spec.ChatID, "text": clipUTF16(m.Text(), limit), "disable_web_page_preview": true})
		return Request{
			Method: "POST", URL: strings.TrimRight(d.Cfg.Channels.Telegram.API, "/") + "/bot" + token + "/sendMessage",
			Header: map[string]string{contentType: jsonType}, Body: body,
		}, nil
	}}
}

// addBearer adds the Authorization header when the channel has a token.
func addBearer(ctx context.Context, s Secrets, ref CredRef, header map[string]string) error {
	if !ref.IsSet() {
		return nil
	}
	token, err := s.Resolve(ctx, ref)
	if err != nil {
		return err
	}
	header[authHeader] = bearer + token
	return nil
}
