package tgbot

// Plan 417 「TG 面板」: the Bot API calls of the Mini App switch, the relay and
// 「发送通知」. Same rules as client.go: the token never leaves the request
// path, errors are redacted.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
)

// BotCommand is one entry of the bot's command menu.
type BotCommand struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

// privateScope: commands / menu for all private chats only.
var privateScope = map[string]string{"type": "all_private_chats"}

// SetMenuWebApp makes the default menu button (all private chats) open the
// Mini App at url.
func (c *Client) SetMenuWebApp(ctx context.Context, text, url string) error {
	return c.call(ctx, "setChatMenuButton", map[string]interface{}{
		"menu_button": map[string]interface{}{"type": "web_app", "text": text, "web_app": WebAppInfo{URL: url}},
	}, nil)
}

// ResetMenu puts the default menu button back.
func (c *Client) ResetMenu(ctx context.Context) error {
	return c.call(ctx, "setChatMenuButton", map[string]interface{}{
		"menu_button": map[string]string{"type": "default"},
	}, nil)
}

// SetPrivateCommands sets the command list shown in private chats.
func (c *Client) SetPrivateCommands(ctx context.Context, cmds []BotCommand) error {
	return c.call(ctx, "setMyCommands", map[string]interface{}{"commands": cmds, "scope": privateScope}, nil)
}

// DeletePrivateCommands removes that list again.
func (c *Client) DeletePrivateCommands(ctx context.Context) error {
	return c.call(ctx, "deleteMyCommands", map[string]interface{}{"scope": privateScope}, nil)
}

// CopyMessage copies a message (any kind) without a 「转发自」 header. caption
// nil keeps the original caption.
func (c *Client) CopyMessage(ctx context.Context, toChat, fromChat, messageID int64, caption *string, replyTo int64) (int64, error) {
	params := map[string]interface{}{"chat_id": toChat, "from_chat_id": fromChat, "message_id": messageID}
	if caption != nil {
		params["caption"] = *caption
	}
	if replyTo > 0 {
		params["reply_parameters"] = map[string]interface{}{"message_id": replyTo, "allow_sending_without_reply": true}
	}
	var out struct {
		MessageID int64 `json:"message_id"`
	}
	if err := c.call(ctx, "copyMessage", params, &out); err != nil {
		return 0, err
	}
	return out.MessageID, nil
}

// React puts one emoji reaction on a message.
func (c *Client) React(ctx context.Context, chatID, messageID int64, emoji string) error {
	return c.call(ctx, "setMessageReaction", map[string]interface{}{
		"chat_id": chatID, "message_id": messageID,
		"reaction": []map[string]string{{"type": "emoji", "emoji": emoji}},
	}, nil)
}

// Photo is an image to send: uploaded once (Data), then re-sent by FileID.
type Photo struct {
	FileID      string
	Name        string
	ContentType string
	Data        []byte
}

// SendPhoto sends a photo (by file id when known, else uploaded) and returns
// the message id and the file id Telegram gave the photo.
func (c *Client) SendPhoto(ctx context.Context, chatID int64, p Photo, caption string, buttons [][]Button) (int64, string, error) {
	var m Message
	if p.FileID != "" {
		params := map[string]interface{}{"chat_id": chatID, "photo": p.FileID}
		if caption != "" {
			params["caption"] = caption
		}
		if len(buttons) > 0 {
			params["reply_markup"] = keyboard(buttons)
		}
		if err := c.call(ctx, "sendPhoto", params, &m); err != nil {
			return 0, "", err
		}
	} else {
		fields := map[string]string{"chat_id": strconv.FormatInt(chatID, 10)}
		if caption != "" {
			fields["caption"] = caption
		}
		if len(buttons) > 0 {
			kb, _ := json.Marshal(keyboard(buttons))
			fields["reply_markup"] = string(kb)
		}
		if err := c.callUpload(ctx, "sendPhoto", fields, "photo", p, &m); err != nil {
			return 0, "", err
		}
	}
	fileID := p.FileID
	if n := len(m.Photo); n > 0 && m.Photo[n-1].FileID != "" {
		fileID = m.Photo[n-1].FileID
	}
	return m.MessageID, fileID, nil
}

// callUpload posts a multipart form with one file.
func (c *Client) callUpload(ctx context.Context, method string, fields map[string]string, fileField string, p Photo, out interface{}) error {
	if c.token == "" {
		return errors.New("telegram: no token")
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			return err
		}
	}
	h := make(textproto.MIMEHeader)
	name := p.Name
	if name == "" {
		name = "image.jpg"
	}
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename=%q`, fileField, name))
	ct := p.ContentType
	if ct == "" {
		ct = "application/octet-stream"
	}
	h.Set("Content-Type", ct)
	fw, err := mw.CreatePart(h)
	if err != nil {
		return err
	}
	if _, err := fw.Write(p.Data); err != nil {
		return err
	}
	if err := mw.Close(); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/bot"+c.token+"/"+method, &body)
	if err != nil {
		return c.redact(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.hc.Do(req)
	if err != nil {
		return c.redact(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return c.redact(err)
	}
	var ar apiResponse
	if err := json.Unmarshal(raw, &ar); err != nil {
		return &APIError{Method: method, Status: resp.StatusCode, Desc: "unexpected answer"}
	}
	if !ar.OK {
		return c.redact(&APIError{Method: method, Status: resp.StatusCode, Code: ar.ErrorCode, Desc: ar.Description, RetryAfter: ar.Parameters.RetryAfter})
	}
	if out != nil && len(ar.Result) > 0 {
		if err := json.Unmarshal(ar.Result, out); err != nil {
			return fmt.Errorf("telegram %s: bad result", method)
		}
	}
	return nil
}
