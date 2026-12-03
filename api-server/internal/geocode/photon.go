// Package geocode — клиент геокодера Photon (self-hosted, данные OpenStreetMap).
package geocode

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Result — адрес в формате контракта API (GeoResult).
type Result struct {
	Label    string  `json:"label"`
	Short    string  `json:"short"`
	District string  `json:"district"`
	Lat      float64 `json:"lat"`
	Lng      float64 `json:"lng"`
}

type Photon struct {
	base    string
	client  *http.Client
	biasLat float64
	biasLng float64
}

func New(base string) *Photon {
	return &Photon{base: strings.TrimRight(base, "/"), client: &http.Client{Timeout: 5 * time.Second}}
}

// SetBias — подсказки ближе к этой точке выше в списке (центр региона).
func (p *Photon) SetBias(lat, lng float64) { p.biasLat, p.biasLng = lat, lng }

type feature struct {
	Geometry struct {
		Coordinates []float64 `json:"coordinates"`
	} `json:"geometry"`
	Properties struct {
		Name        string `json:"name"`
		Street      string `json:"street"`
		HouseNumber string `json:"housenumber"`
		City        string `json:"city"`
		District    string `json:"district"`
		Locality    string `json:"locality"`
		County      string `json:"county"`
		State       string `json:"state"`
		OsmKey      string `json:"osm_key"`
		OsmValue    string `json:"osm_value"`
		Type        string `json:"type"`
	} `json:"properties"`
}

func (p *Photon) get(ctx context.Context, path string, q url.Values) ([]feature, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", p.base+path+"?"+q.Encode(), nil)
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("photon: %s", resp.Status)
	}
	var fc struct {
		Features []feature `json:"features"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&fc); err != nil {
		return nil, err
	}
	return fc.Features, nil
}

// Search — подсказки адреса. near — точка, ближе к которой результаты выше
// (базы организации); nil — центр региона из SetBias.
func (p *Photon) Search(ctx context.Context, query string, limit int, near *[2]float64) ([]Result, error) {
	q := url.Values{"q": {query}, "limit": {strconv.Itoa(limit * 2)}, "lang": {"ru"}}
	lat, lng := p.biasLat, p.biasLng
	if near != nil {
		lat, lng = near[0], near[1]
	}
	if lat != 0 || lng != 0 {
		q.Set("lat", strconv.FormatFloat(lat, 'f', 5, 64))
		q.Set("lon", strconv.FormatFloat(lng, 'f', 5, 64))
		// масштаб города: дома рядом важнее одноимённых улиц в сёлах области
		q.Set("zoom", "12")
		q.Set("location_bias_scale", "0.6")
	}
	fs, err := p.get(ctx, "/api", q)
	if err != nil {
		return nil, err
	}
	out := []Result{}
	seen := map[string]bool{}
	for _, f := range fs {
		r, ok := toResult(f)
		if !ok || seen[r.Short+"|"+r.District] {
			continue
		}
		seen[r.Short+"|"+r.District] = true
		out = append(out, r)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

// Reverse — адрес по координатам (nil — рядом ничего нет).
func (p *Photon) Reverse(ctx context.Context, lat, lng float64) (*Result, error) {
	q := url.Values{"lat": {strconv.FormatFloat(lat, 'f', 6, 64)}, "lon": {strconv.FormatFloat(lng, 'f', 6, 64)}, "lang": {"ru"}, "limit": {"1"}, "radius": {"0.4"}}
	fs, err := p.get(ctx, "/reverse", q)
	if err != nil {
		return nil, err
	}
	for _, f := range fs {
		if r, ok := toResult(f); ok {
			return &r, nil
		}
	}
	return nil, nil
}

func toResult(f feature) (Result, bool) {
	pr := f.Properties
	if len(f.Geometry.Coordinates) < 2 {
		return Result{}, false
	}
	r := Result{Lng: f.Geometry.Coordinates[0], Lat: f.Geometry.Coordinates[1]}
	switch {
	case pr.HouseNumber != "" && pr.Street != "":
		r.Label = pr.Street + ", " + pr.HouseNumber
	case pr.HouseNumber != "" && pr.Name != "":
		r.Label = pr.Name + ", " + pr.HouseNumber
	case pr.Name != "":
		r.Label = pr.Name
	case pr.Street != "":
		r.Label = pr.Street
	default:
		return r, false
	}
	r.Short = Shorten(r.Label)
	if pr.Name != "" && pr.HouseNumber != "" && pr.Street != "" && pr.Name != pr.Street {
		// у здания есть своё имя (ТЦ, школа) — покажем его в подписи
		r.Label = r.Label + " (" + pr.Name + ")"
	}
	parts := []string{}
	for _, v := range []string{pr.District, pr.City} {
		if v != "" && !contains(parts, v) {
			parts = append(parts, v)
		}
	}
	if len(parts) == 0 {
		for _, v := range []string{pr.Locality, pr.County, pr.State} {
			if v != "" {
				parts = append(parts, v)
				break
			}
		}
	}
	r.District = strings.Join(parts, ", ")
	return r, true
}

func contains(a []string, s string) bool {
	for _, x := range a {
		if x == s {
			return true
		}
	}
	return false
}

var abbr = []struct{ long, short string }{
	{"улица", "ул."}, {"проспект", "пр."}, {"переулок", "пер."}, {"бульвар", "бул."},
	{"площадь", "пл."}, {"набережная", "наб."}, {"шоссе", "ш."}, {"проезд", "пр-д"}, {"микрорайон", "мкр."},
}

// Shorten — «улица Ленина, 45» → «ул. Ленина, 45», «Садовая улица, 12» → «ул. Садовая, 12».
func Shorten(label string) string {
	head, tail := label, ""
	if i := strings.Index(label, ","); i >= 0 {
		head, tail = label[:i], label[i:]
	}
	words := strings.Fields(head)
	for i, w := range words {
		for _, a := range abbr {
			if strings.EqualFold(w, a.long) {
				rest := append(append([]string{}, words[:i]...), words[i+1:]...)
				return a.short + " " + strings.Join(rest, " ") + tail
			}
		}
	}
	return label
}
