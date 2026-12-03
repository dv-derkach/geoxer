package geo

import (
	_ "embed"
	"encoding/json"
	"strings"
)

// City — город России для настройки организации: часовой пояс и центр карты.
type City struct {
	City     string  `json:"city"`
	Timezone string  `json:"timezone"`
	Offset   int     `json:"offset"`
	Lat      float64 `json:"lat"`
	Lng      float64 `json:"lng"`
	Label    string  `json:"label"`
}

//go:embed cities.json
var citiesJSON []byte

// Cities — 170 городов (административные центры и города больше 100 тысяч), по алфавиту.
var Cities = func() []City {
	var out []City
	if err := json.Unmarshal(citiesJSON, &out); err != nil {
		panic(err)
	}
	return out
}()

// DefaultCity — город новой организации, пока владелец не выбрал свой.
const DefaultCity = "Москва"

// FindCity ищет город по точному названию.
func FindCity(name string) *City {
	name = strings.TrimSpace(name)
	for i := range Cities {
		if Cities[i].City == name {
			return &Cities[i]
		}
	}
	return nil
}
