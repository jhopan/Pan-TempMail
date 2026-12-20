package parser

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/quotedprintable"
	"strings"

	"github.com/emersion/go-message"
	"github.com/emersion/go-message/mail"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/transform"
)

// go-message menolak membaca badan email yang mengiklankan charset selain
// utf-8/us-ascii kecuali `message.CharsetReader` diisi. Tanpa pengisian ini,
// satu pesan ber-charset windows-1252 membuat SELURUH pesan gagal di-parse
// (penyebab 400 di endpoint receive: pesan SendGrid x.ai ber-charset
// "iso-8859-1" ditolak dengan `message: unhandled charset`).
//
// Konversinya memakai x/text: label yang dikenal diubah ke UTF-8, label yang
// tak dikenal dikembalikan apa adanya supaya pesan tetap tersimpan (byte
// rusak nanti dibersihkan sanitizeUTF8).
var _ = registerCharsetReader()

func registerCharsetReader() int {
	charsetTable := map[string]encoding.Encoding{
		"windows-1252": charmap.Windows1252,
		"iso-8859-1":   charmap.ISO8859_1,
		"latin1":       charmap.ISO8859_1,
		"latin-1":      charmap.ISO8859_1,
		"iso-8859-2":   charmap.ISO8859_2,
		"iso-8859-15":  charmap.ISO8859_15,
		"iso-8859-7":   charmap.ISO8859_7,
		"iso-8859-9":   charmap.ISO8859_9,
		"iso-8859-10":  charmap.ISO8859_10,
		"iso-8859-13":  charmap.ISO8859_13,
		"iso-8859-14":  charmap.ISO8859_14,
		"iso-8859-16":  charmap.ISO8859_16,
		"koi8-r":       charmap.KOI8R,
		"koi8-u":       charmap.KOI8U,
		"ascii":        nil,
		"us-ascii":     nil,
		"utf-8":        nil,
	}
	message.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		enc, ok := charsetTable[strings.ToLower(strings.TrimSpace(label))]
		if !ok || enc == nil {
			return input, nil
		}
		return transform.NewReader(input, enc.NewDecoder()), nil
	}
	return len(charsetTable)
}

func ParseEmail(r io.Reader) (*ParsedEmail, error) {
	entity, err := message.Read(r)
	if err != nil {
		return nil, err
	}
	result := &ParsedEmail{Attachments: []ParsedAttachment{}}
	result.Subject = sanitizeUTF8(decodeHeader(entity.Header.Get("Subject")))
	mediaType, _, _ := entity.Header.ContentType()
	if !strings.HasPrefix(mediaType, "multipart/") {
		body, _ := io.ReadAll(entity.Body)
		decoded := decodeBody(body, entity.Header.Get("Content-Transfer-Encoding"))
		decoded = sanitizeUTF8(decoded)
		if mediaType == "text/html" {
			result.HtmlBody = decoded
		} else {
			result.TextBody = decoded
		}
		return result, nil
	}
	mr := mail.NewReader(entity)
	parseParts(mr, result)
	return result, nil
}

func parseParts(mr *mail.Reader, result *ParsedEmail) {
	for {
		part, err := mr.NextPart()
		if err != nil {
			break
		}
		switch h := part.Header.(type) {
		case *mail.InlineHeader:
			contentType, _, _ := h.ContentType()
			body, _ := io.ReadAll(part.Body)
			decoded := decodeBody(body, h.Get("Content-Transfer-Encoding"))
			decoded = sanitizeUTF8(decoded)
			if contentType == "text/plain" && result.TextBody == "" {
				result.TextBody = decoded
			}
			if contentType == "text/html" && result.HtmlBody == "" {
				result.HtmlBody = decoded
			}
		case *mail.AttachmentHeader:
			filename, _ := h.Filename()
			contentType, _, _ := h.ContentType()
			body, _ := io.ReadAll(part.Body)
			decoded := decodeBodyBytes(body, h.Get("Content-Transfer-Encoding"))
			result.Attachments = append(result.Attachments, ParsedAttachment{
				FileName: filename, ContentType: contentType, Data: decoded,
			})
		}
	}
}

func decodeHeader(s string) string {
	dec := new(mime.WordDecoder)
	decoded, err := dec.DecodeHeader(s)
	if err != nil {
		return s
	}
	return decoded
}

func decodeBody(data []byte, encoding string) string {
	return string(decodeBodyBytes(data, encoding))
}

func decodeBodyBytes(data []byte, encoding string) []byte {
	encoding = strings.ToLower(strings.TrimSpace(encoding))
	switch encoding {
	case "base64":
		decoded := make([]byte, base64.StdEncoding.DecodedLen(len(data)))
		n, err := base64.StdEncoding.Decode(decoded, data)
		if err != nil {
			return data
		}
		return decoded[:n]
	case "quoted-printable":
		qpr := quotedprintable.NewReader(bytes.NewReader(data))
		decoded, err := io.ReadAll(qpr)
		if err != nil {
			return data
		}
		return decoded
	default:
		return data
	}
}

func sanitizeUTF8(s string) string {
	return strings.ToValidUTF8(s, "")
}
