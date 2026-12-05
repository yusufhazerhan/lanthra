package plain

import (
	"strings"
)

// PlaceTR describes where something happened, in Turkish, from a step (F6.8).
func PlaceTR(kind, tech, screen string) string {
	switch kind {
	case "ekran":
		if screen == "" {
			screen = tech
		}
		return screen + " ekranı"
	case "istek":
		return "\"" + resource(tech) + "\" isteği (" + tech + ")"
	case "veri":
		op, table := dataParts(tech)
		switch op {
		case "select":
			return "\"" + table + "\" tablosunun okunması"
		case "insert", "upsert":
			return "\"" + table + "\" tablosuna yazılması"
		case "update":
			return "\"" + table + "\" tablosunun güncellenmesi"
		case "delete":
			return "\"" + table + "\" tablosundan silinmesi"
		case "rpc":
			return "\"" + strings.TrimPrefix(table, "rpc/") + "\" veritabanı işlevinin çağrılması"
		}
		return "\"" + table + "\" verisine erişim"
	case "dis":
		return "\"" + hostOf(tech) + "\" servisine yapılan çağrı"
	case "is":
		return "\"" + tech + "\" arka plan işi"
	}
	return "uygulama"
}

// PlaceEN is PlaceTR in English.
func PlaceEN(kind, tech, screen string) string {
	switch kind {
	case "ekran":
		if screen == "" {
			screen = tech
		}
		return "the " + screen + " screen"
	case "istek":
		return "the \"" + resource(tech) + "\" request (" + tech + ")"
	case "veri":
		op, table := dataParts(tech)
		switch op {
		case "select":
			return "reading the \"" + table + "\" table"
		case "insert", "upsert":
			return "writing to the \"" + table + "\" table"
		case "update":
			return "updating the \"" + table + "\" table"
		case "delete":
			return "deleting from the \"" + table + "\" table"
		case "rpc":
			return "calling the \"" + strings.TrimPrefix(table, "rpc/") + "\" database function"
		}
		return "accessing \"" + table + "\""
	case "dis":
		return "the call to \"" + hostOf(tech) + "\""
	case "is":
		return "the \"" + tech + "\" background job"
	}
	return "the app"
}

// resource is the last meaningful path segment of "POST /api/odeme/bildirim" → "odeme/bildirim"
// without placeholders; "GET /api/urunler/[id]" → "urunler".
func resource(tech string) string {
	parts := strings.Fields(tech)
	p := tech
	if len(parts) == 2 {
		p = parts[1]
	}
	var segs []string
	for _, s := range strings.Split(p, "/") {
		if s == "" || s == "api" || strings.HasPrefix(s, "[") || strings.HasPrefix(s, "v1") || strings.HasPrefix(s, "v2") {
			continue
		}
		segs = append(segs, s)
	}
	if len(segs) == 0 {
		return p
	}
	if len(segs) > 2 {
		segs = segs[len(segs)-2:]
	}
	return strings.Join(segs, "/")
}

func dataParts(tech string) (op, table string) {
	op, table, ok := strings.Cut(tech, " ")
	if !ok {
		return "", tech
	}
	return op, table
}

// Name is a flow or step name in both languages.
type Name struct {
	TR string `json:"tr"`
	EN string `json:"en"`
}

// FlowName names a flow plainly from its trigger (F6.8).
func FlowName(trigger, label, screen, firstKind, firstTech string) Name {
	switch trigger {
	case "eylem":
		return Name{TR: label + " (" + PlaceTR("ekran", "", screen) + ")", EN: label + " (" + PlaceEN("ekran", "", screen) + ")"}
	case "yukleme":
		return Name{TR: capitalize(PlaceTR("ekran", "", screen), "tr") + " açılıyor", EN: "Opening " + PlaceEN("ekran", "", screen)}
	}
	return Name{TR: capitalize(PlaceTR(firstKind, firstTech, ""), "tr"), EN: capitalize(PlaceEN(firstKind, firstTech, ""), "en")}
}
