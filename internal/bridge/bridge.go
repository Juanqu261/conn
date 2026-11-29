// Package bridge sends Conn events out to a team's Slack or Discord through
// incoming webhooks (decision 0014). It never reads from either service.
//
// A webhook URL is a secret. It is accepted only for two exact hosts, held in
// secret.String, stored only as AES-256-GCM ciphertext bound to its bridge,
// and never written to a log line, an error, an event, or a response.
package bridge

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"uuid"

	"github.com/Juanqu261/conn/internal/protocol"
	"github.com/Juanqu261/conn/internal/secret"
)

// Accepted webhook origins and path prefixes.
const (
	SlackHost     = "hooks.slack.com"
	slackPrefix   = "/services/"
	DiscordHost   = "discord.com"
	discordPrefix = "/api/webhooks/"
	maxURLBytes   = 2048
)

// ErrURL means a webhook URL was refused. Its message never quotes the URL.
var ErrURL = errors.New("only a Slack incoming-webhook URL on https://hooks.slack.com/services/ or a Discord webhook URL on https://discord.com/api/webhooks/ is accepted")

// Validate returns the bridge kind of a webhook URL: https, an exact host,
// the service's webhook path, and no user information, port, query, or
// fragment. Anything else is refused, which closes the request-forgery path
// a free-form URL would open.
func Validate(raw secret.String) (string, error) {
	value := raw.Reveal()
	if len(value) == 0 || len(value) > maxURLBytes || !utf8.ValidString(value) {
		return "", ErrURL
	}
	for _, r := range value {
		if r <= ' ' || r == 0x7f || r > '~' {
			return "", ErrURL
		}
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Opaque != "" ||
		parsed.Port() != "" || strings.Contains(parsed.Host, ":") ||
		parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || strings.Contains(value, "#") ||
		parsed.RawPath != "" || strings.Contains(parsed.Path, "%") {
		return "", ErrURL
	}
	var kind, prefix string
	switch parsed.Host {
	case SlackHost:
		kind, prefix = protocol.BridgeSlack, slackPrefix
	case DiscordHost:
		kind, prefix = protocol.BridgeDiscord, discordPrefix
	default:
		return "", ErrURL
	}
	rest, ok := strings.CutPrefix(parsed.Path, prefix)
	if !ok || rest == "" {
		return "", ErrURL
	}
	for _, segment := range strings.Split(rest, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", ErrURL
		}
	}
	return kind, nil
}

// Hint is what owners see instead of the URL: its host and last four
// characters.
func Hint(raw secret.String) string {
	value := raw.Reveal()
	host := ""
	if parsed, err := url.Parse(value); err == nil {
		host = parsed.Host
	}
	tail := value
	if len(tail) > 4 {
		tail = tail[len(tail)-4:]
	}
	return host + " …" + tail
}

// Keyring holds CONN_SECRET_KEY and any earlier keys still able to open
// stored ciphertext.
type Keyring struct {
	currentID string
	keys      map[string][]byte
}

// KeyBytes is the length of a CONN_SECRET_KEY.
const KeyBytes = 32

// ErrKey means a key setting is malformed. Its message never quotes a key.
var ErrKey = errors.New("CONN_SECRET_KEY must be 32 random bytes encoded as base64; generate one with: openssl rand -base64 32")

// ParseKeyring reads the current key and optional comma-separated earlier
// keys, each 32 bytes of base64.
func ParseKeyring(current secret.String, previous secret.String) (*Keyring, error) {
	key, err := decodeKey(current.Reveal())
	if err != nil {
		return nil, err
	}
	ring := &Keyring{currentID: KeyID(key), keys: map[string][]byte{}}
	ring.keys[ring.currentID] = key
	for _, item := range strings.Split(previous.Reveal(), ",") {
		if strings.TrimSpace(item) == "" {
			continue
		}
		old, err := decodeKey(item)
		if err != nil {
			return nil, fmt.Errorf("CONN_SECRET_KEY_PREVIOUS: %w", err)
		}
		ring.keys[KeyID(old)] = old
	}
	return ring, nil
}

func decodeKey(value string) ([]byte, error) {
	value = strings.TrimSpace(value)
	for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if key, err := encoding.DecodeString(value); err == nil && len(key) == KeyBytes {
			return key, nil
		}
	}
	return nil, ErrKey
}

// KeyID names a key without revealing it: the first 8 bytes of SHA-256 over
// a fixed label and the key, in hex.
func KeyID(key []byte) string {
	sum := sha256.Sum256(append([]byte("conn-secret-key-id\x00"), key...))
	return hex.EncodeToString(sum[:8])
}

// CurrentID is the ID of the key Seal uses.
func (k *Keyring) CurrentID() string { return k.currentID }

// Seal encrypts a webhook URL for one bridge with the current key. The
// bridge ID is associated data, so a ciphertext copied to another bridge
// does not open.
func (k *Keyring) Seal(bridgeID uuid.UUID, raw secret.String) ([]byte, string, error) {
	aead, err := newAEAD(k.keys[k.currentID])
	if err != nil {
		return nil, "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, "", err
	}
	return aead.Seal(nonce, nonce, []byte(raw.Reveal()), bridgeID[:]), k.currentID, nil
}

// ErrUnknownKey means a ciphertext was sealed with a key this server no
// longer has.
var ErrUnknownKey = errors.New("the bridge URL was sealed with a key that is not in CONN_SECRET_KEY or CONN_SECRET_KEY_PREVIOUS")

// Open decrypts a stored webhook URL.
func (k *Keyring) Open(bridgeID uuid.UUID, ciphertext []byte, keyID string) (secret.String, error) {
	key, ok := k.keys[keyID]
	if !ok {
		return secret.String{}, ErrUnknownKey
	}
	aead, err := newAEAD(key)
	if err != nil {
		return secret.String{}, err
	}
	if len(ciphertext) < aead.NonceSize()+aead.Overhead() {
		return secret.String{}, errors.New("the stored bridge URL is damaged")
	}
	plain, err := aead.Open(nil, ciphertext[:aead.NonceSize()], ciphertext[aead.NonceSize():], bridgeID[:])
	if err != nil {
		return secret.String{}, errors.New("the stored bridge URL does not open with its key")
	}
	return secret.New(string(plain)), nil
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// Message is what one bridged event says: a sentence of names and a Lab
// link. It is rendered in the event transaction and stored with the
// delivery, so the worker reads nothing else.
type Message struct {
	Text string `json:"text"`
	Link string `json:"link"`
}

// LinkLabel is the visible text of every Lab link.
const LinkLabel = "Open in Conn Lab"

// Body renders a message for one service. Slack gets the sentence and a
// button; Discord gets the sentence and a masked link with mentions
// disabled, so no login can ping anyone. The link is never visible text.
func Body(kind string, m Message) ([]byte, error) {
	switch kind {
	case protocol.BridgeSlack:
		text := slackEscape(m.Text)
		return json.Marshal(map[string]any{
			"text": text,
			"blocks": []any{
				map[string]any{"type": "section", "text": map[string]any{"type": "mrkdwn", "text": text}},
				map[string]any{"type": "actions", "elements": []any{map[string]any{
					"type": "button", "text": map[string]any{"type": "plain_text", "text": LinkLabel}, "url": m.Link,
				}}},
			},
		})
	case protocol.BridgeDiscord:
		return json.Marshal(map[string]any{
			"content":          discordEscape(m.Text) + "\n[" + LinkLabel + "](<" + m.Link + ">)",
			"allowed_mentions": map[string]any{"parse": []string{}},
		})
	}
	return nil, fmt.Errorf("unknown bridge kind %q", kind)
}

// slackEscape escapes the three characters Slack's mrkdwn treats as markup,
// so text cannot form a link or a <!channel> mention.
func slackEscape(text string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(text)
}

// discordEscape backslash-escapes Discord Markdown so names cannot format,
// link, or hide text.
func discordEscape(text string) string {
	var out strings.Builder
	for _, r := range text {
		if strings.ContainsRune("\\*_~`|>[]()#-<@:", r) {
			out.WriteByte('\\')
		}
		out.WriteRune(r)
	}
	return out.String()
}
