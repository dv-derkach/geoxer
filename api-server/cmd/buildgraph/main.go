// buildgraph — собирает пешеходный граф дорог Geoxer из выгрузки OpenStreetMap.
//
//	buildgraph -in region.osm.pbf -out graph.bin
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"time"

	"geoxer/api-server/internal/routing"
)

func main() {
	in := flag.String("in", "../data/region.osm.pbf", "выгрузка OSM (.pbf)")
	out := flag.String("out", "../data/graph.bin", "куда записать граф")
	flag.Parse()
	log.SetFlags(log.Ltime)
	t0 := time.Now()
	g, st, err := routing.BuildFromPBF(context.Background(), *in)
	if err != nil {
		log.Fatalf("сборка графа: %v", err)
	}
	if err := g.Save(*out); err != nil {
		log.Fatalf("запись графа: %v", err)
	}
	fi, _ := os.Stat(*out)
	log.Printf("готово за %s: %d узлов, %d рёбер (отброшено мелких компонент: %d), файл %s, %.1f МБ",
		time.Since(t0).Round(time.Millisecond), st.Nodes, st.Edges, st.DroppedNodes, *out, float64(fi.Size())/1e6)
}
