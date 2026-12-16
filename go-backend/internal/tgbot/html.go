package tgbot

// Plan 419: the bot's user-facing panel messages use Telegram's
// parse_mode=HTML — icons, bold titles, a monospace text bar, <code> for
// things to copy, expandable blockquotes for long lists. Rules:
//   - every dynamic value (user / server / node names, URLs, codes) goes
//     through Esc — nothing typed by a user or an admin becomes markup;
//   - the visible length is capped with CapHTML (open tags are closed at
//     the cut, entities are never split);
//   - Telegram refusing the markup (400 「can't parse entities」) makes the
//     client send the same text once more as plain text (StripHTML).
// The relay to the admins and the admin's own 发送通知 text stay plain.

import (
	"context"
	"errors"
	"html"
	"math"
	"net/http"
	"strings"
	"unicode/utf8"
)

// Esc escapes a dynamic value for parse_mode=HTML (<, >, &, quotes).
func Esc(s string) string { return html.EscapeString(s) }

// EscLine: Esc(oneLine(s, max)).
func EscLine(s string, max int) string { return Esc(oneLine(s, max)) }

// Bold wraps already-safe HTML in <b>.
func Bold(s string) string { return "<b>" + s + "</b>" }

// Code: a dynamic value as tap-to-copy monospace.
func Code(s string) string { return "<code>" + Esc(s) + "</code>" }

// barCells: width of the text bar.
const barCells = 10

// TextBar: 「▰▰▱▱▱▱▱▱▱▱」 for percent (0–100+); any use > 0 shows one cell.
func TextBar(percent float64) string {
	if math.IsNaN(percent) || percent < 0 {
		percent = 0
	}
	n := int(math.Round(percent / 100 * barCells))
	if n > barCells {
		n = barCells
	}
	if n == 0 && percent > 0 {
		n = 1
	}
	return "<code>" + strings.Repeat("▰", n) + strings.Repeat("▱", barCells-n) + "</code>"
}

// Sep: the thin separator line between sections.
const Sep = "┈┈┈┈┈┈┈┈┈┈┈┈"

// AccountSep: between the blocks of several accounts.
const AccountSep = "━━━━━━━━━━━━"

// htmlToken walks s: a tag (<…>), an entity (&…;) or one rune of text.
func htmlToken(s string, i int) (tok string, visible bool) {
	switch s[i] {
	case '<':
		if j := strings.IndexByte(s[i:], '>'); j > 0 {
			return s[i : i+j+1], false
		}
	case '&':
		if j := strings.IndexByte(s[i:], ';'); j > 1 && j <= 10 {
			return s[i : i+j+1], true
		}
	}
	_, size := utf8.DecodeRuneInString(s[i:])
	return s[i : i+size], true
}

// tagName: "b" of <b>, </b>, <blockquote expandable> → "blockquote"; closing.
func tagName(tok string) (name string, closing bool) {
	t := strings.TrimSuffix(strings.TrimPrefix(tok, "<"), ">")
	if strings.HasPrefix(t, "/") {
		closing = true
		t = t[1:]
	}
	if i := strings.IndexAny(t, " \t\n"); i >= 0 {
		t = t[:i]
	}
	return strings.ToLower(t), closing
}

// VisibleLen: the length Telegram counts (text after parsing; an entity is
// one character).
func VisibleLen(s string) int {
	n := 0
	for i := 0; i < len(s); {
		tok, vis := htmlToken(s, i)
		if vis {
			n++
		}
		i += len(tok)
	}
	return n
}

// CapHTML cuts s after max visible characters (adds 「…」) and closes the
// tags that are open at the cut, so the markup stays valid.
func CapHTML(s string, max int) string {
	if VisibleLen(s) <= max {
		return s
	}
	var b strings.Builder
	var open []string
	n := 0
	for i := 0; i < len(s); {
		tok, vis := htmlToken(s, i)
		if vis {
			if n >= max {
				break
			}
			n++
		} else if name, closing := tagName(tok); name != "" {
			if closing {
				for k := len(open) - 1; k >= 0; k-- {
					if open[k] == name {
						open = open[:k]
						break
					}
				}
			} else {
				open = append(open, name)
			}
		}
		b.WriteString(tok)
		i += len(tok)
	}
	b.WriteString("…")
	for k := len(open) - 1; k >= 0; k-- {
		b.WriteString("</" + open[k] + ">")
	}
	return b.String()
}

// StripHTML: the plain-text fallback (tags dropped, entities decoded).
func StripHTML(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		tok, vis := htmlToken(s, i)
		if vis {
			b.WriteString(tok)
		}
		i += len(tok)
	}
	return html.UnescapeString(b.String())
}

// isEntityErr: Telegram refused the markup itself.
func isEntityErr(err error) bool {
	var ae *APIError
	if !errors.As(err, &ae) {
		return false
	}
	code := ae.Code
	if code == 0 {
		code = ae.Status
	}
	return code == http.StatusBadRequest && strings.Contains(strings.ToLower(ae.Desc), "parse entities")
}

// SendHTML sends parse_mode=HTML text; a markup refusal is retried once as
// plain text (StripHTML) so the user still gets the message.
func (c *Client) SendHTML(ctx context.Context, chatID int64, text string, buttons [][]Button) (int64, error) {
	id, err := c.sendMessage(ctx, chatID, text, "HTML", buttons)
	if err != nil && isEntityErr(err) {
		return c.sendMessage(ctx, chatID, StripHTML(text), "", buttons)
	}
	return id, err
}

// EditHTML: EditMessage with parse_mode=HTML and the same plain fallback.
func (c *Client) EditHTML(ctx context.Context, chatID, messageID int64, text string, buttons [][]Button) error {
	err := c.editMessage(ctx, chatID, messageID, text, "HTML", buttons)
	if err != nil && isEntityErr(err) {
		return c.editMessage(ctx, chatID, messageID, StripHTML(text), "", buttons)
	}
	return err
}
