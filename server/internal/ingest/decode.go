// Package ingest receives OTLP/HTTP data (F1.3–F1.10).
package ingest

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// Encoding of an OTLP/HTTP body.
type Encoding string

const (
	Protobuf Encoding = "protobuf"
	JSON     Encoding = "json"
)

// ErrTooLarge is returned when the (decompressed) body exceeds the limit.
var ErrTooLarge = errors.New("gövde çok büyük")

// Decode reads an OTLP/HTTP request body into m.
func Decode(r *http.Request, m proto.Message, maxBytes int64) (Encoding, error) {
	var body io.Reader = r.Body
	if strings.EqualFold(r.Header.Get("Content-Encoding"), "gzip") {
		gz, err := gzip.NewReader(r.Body)
		if err != nil {
			return "", fmt.Errorf("gzip: %w", err)
		}
		defer gz.Close()
		body = gz
	}
	raw, err := io.ReadAll(io.LimitReader(body, maxBytes+1))
	if err != nil {
		return "", err
	}
	if int64(len(raw)) > maxBytes {
		return "", ErrTooLarge
	}

	ct := strings.ToLower(r.Header.Get("Content-Type"))
	switch {
	case strings.HasPrefix(ct, "application/x-protobuf"), strings.HasPrefix(ct, "application/protobuf"):
		return Protobuf, proto.Unmarshal(raw, m)
	case strings.HasPrefix(ct, "application/json"):
		fixed, err := hexIDsToBase64(raw)
		if err != nil {
			return JSON, err
		}
		return JSON, protojson.UnmarshalOptions{DiscardUnknown: true}.Unmarshal(fixed, m)
	default:
		return "", fmt.Errorf("desteklenmeyen içerik türü %q", ct)
	}
}

// idFields are the OTLP/JSON byte fields encoded as hex (OTLP spec), which protojson would
// otherwise read as base64 and silently corrupt (F0.11).
var idFields = map[string]bool{"traceId": true, "spanId": true, "parentSpanId": true}

func hexIDsToBase64(raw []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("json: %w", err)
	}
	if err := walk(v); err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

func walk(v any) error {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			if s, ok := val.(string); ok && idFields[k] {
				if s == "" {
					continue
				}
				b, err := hex.DecodeString(s)
				if err != nil {
					return fmt.Errorf("%s onaltılık değil: %q", k, s)
				}
				x[k] = base64.StdEncoding.EncodeToString(b)
				continue
			}
			if err := walk(val); err != nil {
				return err
			}
		}
	case []any:
		for _, e := range x {
			if err := walk(e); err != nil {
				return err
			}
		}
	}
	return nil
}

// Reply writes an empty export response in the request's encoding.
func Reply(w http.ResponseWriter, enc Encoding, m proto.Message) {
	if enc == JSON {
		b, _ := protojson.Marshal(m)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
		return
	}
	b, _ := proto.Marshal(m)
	w.Header().Set("Content-Type", "application/x-protobuf")
	_, _ = w.Write(b)
}
